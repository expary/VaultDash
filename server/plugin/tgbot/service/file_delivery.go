package service

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	fileShareCode       = regexp.MustCompile(`^R_[A-Za-z0-9_-]{24}$`)
	errShareUnavailable = errors.New("该分享已失效、已领完或暂停使用，请联系资源提供者。")
	errDeliveryPending  = errors.New("该合集正在发送，请稍候。")
	errMemberRequired   = errors.New("请先加入资源提供者指定的群组或频道，再打开分享链接。")
)

type fileAccess struct {
	Share         model.TgShare
	Resource      model.TgResource
	CommentTaskID uint
}

// 分享 ID 仅定位当前账号和 Bot 下的合集。追加权限和领取条件由各自的入口检查。
func lookupFileShare(db *gorm.DB, bot model.TgBot, code string) (fileAccess, error) {
	var a fileAccess
	if !fileShareCode.MatchString(code) {
		return a, errShareUnavailable
	}
	q := db.Where("owner_id = ? AND bot_record_id = ? AND code = ?", bot.OwnerID, bot.ID, code).Limit(1).Find(&a.Share)
	if q.Error != nil {
		return a, errStorage
	}
	if q.RowsAffected == 0 || a.Share.Code != code {
		return a, errShareUnavailable
	}
	q = db.Model(&model.TgResource{}).Joins("JOIN telegram_warehouses w ON w.id = telegram_resources.warehouse_id AND w.owner_id = telegram_resources.owner_id AND w.bot_record_id = telegram_resources.bot_record_id").Where("telegram_resources.id = ? AND telegram_resources.owner_id = ? AND telegram_resources.bot_record_id = ? AND telegram_resources.status IN ? AND w.enabled = ?", a.Share.ResourceID, bot.OwnerID, bot.ID, []string{"ready", "paused"}, true).Limit(1).Find(&a.Resource)
	if q.Error != nil {
		return a, errStorage
	}
	if q.RowsAffected == 0 {
		return a, errShareUnavailable
	}
	return a, nil
}

func canReceiveShare(share model.TgShare) bool {
	return share.Enabled && (share.ExpiresAt == nil || share.ExpiresAt.After(time.Now()))
}

// 接收 /start 时和每批发送前分别核对。暂停、重置、解绑后旧链接和旧队列均不能继续分发。
func accessFileShare(db *gorm.DB, bot model.TgBot, code string) (fileAccess, error) {
	a, err := lookupFileShare(db, bot, code)
	if err == nil && (a.Resource.Status != "ready" || !canReceiveShare(a.Share)) {
		err = errShareUnavailable
	}
	return a, err
}

func (s *TgBotService) verifyRecipient(ctx context.Context, token, chat, user string) error {
	if chat == "" {
		return nil
	}
	id, _ := strconv.ParseInt(user, 10, 64)
	member, code, retry := fileCall[groupMember](ctx, s.client, token, "getChatMember", map[string]any{"chat_id": chat, "user_id": id})
	if code == http.StatusTooManyRequests {
		return telegramRateLimit(retry)
	}
	if code == 0 || code >= 500 {
		return errGroupBusy
	}
	if code != http.StatusOK || member.User.ID != id {
		return errMemberRequired
	}
	switch member.Status {
	case "creator", "administrator", "member":
		return nil
	case "restricted":
		if member.IsMember != nil && *member.IsMember {
			return nil
		}
	}
	return errMemberRequired
}

func (s *TgBotService) handleFileDelivery(ctx context.Context, bot model.TgBot, cfg model.TgFileConfig, token string, u fileUpdate) (bool, error) {
	m, user, chat := u.origin()
	if m == nil || m.Chat.Type != "private" {
		return false, nil
	}
	var code, action string
	var selection uint64
	if cb := u.Callback; cb != nil {
		parts := strings.Split(cb.Data, ":")
		if len(parts) != 4 || parts[0] != "out" {
			return false, nil
		}
		s.answerFileCallback(ctx, token, cb.ID)
		action, code = parts[1], parts[2]
		var err error
		selection, err = strconv.ParseUint(parts[3], 10, 63)
		if err != nil {
			return true, nil
		}
		if action != "next" && action != "pick" && action != "list" {
			return true, nil
		}
	} else {
		cmd, arg := fileCommand(m.Text, bot.Username)
		if cmd == "/start" && arg == "" {
			return resumeCommentLinks(s.db.WithContext(ctx), bot, user)
		}
		if cmd != "/start" {
			return false, nil
		}
		code = arg
	}
	db := s.db.WithContext(ctx)
	say := func(text string) { s.fileNotice(ctx, token, chat, 0, text, nil) }
	var a fileAccess
	var err error
	var entry string
	if strings.HasPrefix(code, "C_") {
		entry = code
		a, err = accessCommentLink(db, bot, user, code)
		code = a.Share.Code
	} else {
		a, err = accessFileShare(db, bot, code)
	}
	if errors.Is(err, errStorage) {
		return true, err
	}
	if err != nil {
		say(err.Error())
		return true, nil
	}
	if err = s.verifyRecipient(ctx, token, a.Share.RequiredChatID, user); err != nil {
		say(err.Error())
		return true, nil
	}
	if a.Share.Mode == "catalog" && (action == "" || action == "list") {
		if a.Share.MaxClaims > 0 && a.Share.Claims >= a.Share.MaxClaims {
			say(errShareUnavailable.Error())
			return true, nil
		}
		if selection > 1000000 {
			return true, nil
		}
		if entry != "" {
			a.Share.Code = entry // 按目录领取的按钮沿用本人入口。
		}
		return true, s.fileCatalog(ctx, token, chat, a, int(selection), m.ID, action == "list")
	}
	if action == "list" || action == "pick" && a.Share.Mode != "catalog" {
		return true, nil
	}
	var job model.TgDelivery
	var repeat, quiet bool
	err = fileTransaction(db, func(tx *gorm.DB) error {
		var share model.TgShare
		found := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND owner_id = ? AND bot_record_id = ? AND code = ? AND enabled = ?", a.Share.ID, bot.OwnerID, bot.ID, code, true).Limit(1).Find(&share)
		if found.Error != nil {
			return errStorage
		}
		if share.ID == 0 || !canReceiveShare(share) || share.RequiredChatID != a.Share.RequiredChatID || share.Mode != a.Share.Mode {
			return errShareUnavailable
		}
		// 初领和每次续领都可能先于轮询位置提交。队列重建后允许复用历史更新号。
		for _, table := range []any{&model.TgDelivery{}, &model.TgDeliveryResume{}} {
			var seen int64
			if tx.Model(table).Where("bot_record_id = ? AND queue_epoch = ? AND update_id = ?", bot.ID, cfg.QueueEpoch, u.UpdateID).Count(&seen).Error != nil {
				return errStorage
			}
			if seen != 0 {
				repeat = true
				return nil
			}
		}
		var old model.TgDelivery
		lookup := tx.Where("owner_id = ? AND bot_record_id = ? AND user_id = ? AND share_id = ? AND link_code = ?", bot.OwnerID, bot.ID, user, share.ID, code)
		if action == "next" {
			lookup = lookup.Where("id = ?", selection)
		}
		if lookup.Order("id DESC").Limit(1).Find(&old).Error != nil {
			return errStorage
		}
		if old.ID != 0 {
			if old.Waiting && old.Reserved && old.NextAt.After(time.Now()) {
				if old.CommentTaskID != a.CommentTaskID || old.CommentTaskID == 0 && old.EntryCode != entry {
					return errShareUnavailable
				}
				if old.Mode != share.Mode || action == "next" && old.NoticeID != m.ID || action == "pick" && (len(old.ItemIDs) != 1 || uint64(old.ItemIDs[0]) != selection) {
					return errShareUnavailable
				}
				resume := model.TgDeliveryResume{OwnerID: bot.OwnerID, BotRecordID: bot.ID, QueueEpoch: cfg.QueueEpoch, UpdateID: u.UpdateID, DeliveryID: old.ID}
				if tx.Create(&resume).Error != nil {
					return errStorage
				}
				job = old
				job.EntryCode = entry
				job.PageStart = job.SentCount
				job.Waiting = false
				job.Status = "queued"
				job.NextAt = time.Now().UTC()
				job.LastError = ""
				job.Attempts = 0
				return mutationResult(tx.Model(&job).Where("waiting = ?", true).Select("EntryCode", "PageStart", "Waiting", "Status", "NextAt", "LastError", "Attempts", "UpdatedAt").Updates(&job))
			}
			justStarted := time.Since(old.CreatedAt) < 4*time.Second
			if old.Reserved || justStarted && old.Mode != "catalog" {
				quiet = justStarted && (action != "pick" || len(old.ItemIDs) == 1 && uint64(old.ItemIDs[0]) == selection)
				return errDeliveryPending
			}
		}
		if action == "next" {
			return errShareUnavailable
		}
		// 沿用每分钟的领取限制，连续请求只发首条进度提示，按钮仍即时响应。
		var recent []struct{ CreatedAt time.Time }
		if tx.Model(&model.TgDelivery{}).Select("created_at").Where("bot_record_id = ? AND user_id = ? AND created_at > ?", bot.ID, user, time.Now().UTC().Add(-time.Minute)).Order("created_at DESC").Limit(20).Find(&recent).Error != nil {
			return errStorage
		}
		if len(recent) >= 20 {
			return errors.New("领取请求过于频繁，请稍后再试。")
		}
		quiet = len(recent) > 0 && time.Since(recent[0].CreatedAt) < 4*time.Second
		itemsQuery := tx.Where("owner_id = ? AND bot_record_id = ? AND resource_id = ?", bot.OwnerID, bot.ID, a.Resource.ID)
		if action == "pick" {
			itemsQuery = itemsQuery.Where("id = ?", selection)
		}
		var items []model.TgResourceItem
		if itemsQuery.Select("id,kind").Order("position,id").Find(&items).Error != nil {
			return errStorage
		}
		if len(items) == 0 {
			return errShareUnavailable
		}
		reservation := tx.Model(&model.TgShare{}).Where("id = ? AND code = ? AND enabled = ? AND (expires_at IS NULL OR expires_at > ?) AND (max_claims = 0 OR claims + reserved < max_claims)", share.ID, code, true, time.Now().UTC()).UpdateColumn("reserved", gorm.Expr("reserved + 1"))
		if reservation.Error != nil {
			return errStorage
		}
		if reservation.RowsAffected != 1 {
			return errShareUnavailable
		}
		job = model.TgDelivery{EntryCode: entry, OwnerID: bot.OwnerID, BotRecordID: bot.ID, ResourceID: a.Resource.ID, ShareID: share.ID, UserID: user, LinkCode: code, UpdateID: u.UpdateID, Mode: share.Mode, TotalCount: len(items), Reserved: true, Status: "queued", NextAt: time.Now().UTC().Add(2 * time.Second)}
		job.CommentTaskID = a.CommentTaskID
		job.QueueEpoch = cfg.QueueEpoch
		for _, i := range items {
			job.ItemIDs = append(job.ItemIDs, i.ID)
			if i.Kind != "text" {
				job.TotalFiles++
			}
		}
		return fileResult(tx.Create(&job).Error)
	})
	if errors.Is(err, errStorage) {
		return true, err
	}
	if errors.Is(err, errDeliveryPending) && quiet {
		return true, nil
	}
	if err != nil {
		say(err.Error())
		return true, nil
	}
	if repeat || quiet {
		return true, nil
	}
	if job.NoticeID == 0 {
		text := fileSummary(a.Resource, "共")
		if a.Resource.Description != "" {
			text += "\n" + html.EscapeString(a.Resource.Description)
		}
		if job.Mode == "catalog" {
			text = "<b>" + html.EscapeString(a.Resource.Title) + "</b>\n正在发送所选内容。"
		} else {
			text += "\n正在按顺序发送，请稍候。"
		}
		notice := s.fileNotice(ctx, token, chat, 0, text, nil)
		if notice > 0 && db.Model(&job).UpdateColumn("notice_id", notice).Error != nil {
			return true, errStorage
		}
	}
	return true, nil
}

func (s *TgBotService) fileCatalog(ctx context.Context, token, chat string, a fileAccess, page int, notice int64, edit bool) error {
	const size = 8
	var items []model.TgResourceItem
	if s.db.WithContext(ctx).Where("resource_id = ? AND owner_id = ?", a.Resource.ID, a.Resource.OwnerID).Order("position,id").Offset(page*size).Limit(size+1).Find(&items).Error != nil {
		return errStorage
	}
	if len(items) == 0 {
		return nil
	}
	button := func(label, action string, id uint) fileButton {
		return fileAction(label, fmt.Sprintf("out:%s:%s:%d", action, a.Share.Code, id))
	}
	var keys fileKeys
	for _, i := range items[:min(size, len(items))] {
		keys = append(keys, []fileButton{button(fmt.Sprintf("%d　%s", i.Position, fileShort(fileLabel(i), 30)), "pick", i.ID)})
	}
	var nav []fileButton
	if page > 0 {
		nav = append(nav, button("上一页", "list", uint(page-1)))
	}
	if len(items) > size {
		nav = append(nav, button("下一页", "list", uint(page+1)))
	}
	if len(nav) > 0 {
		keys = append(keys, nav)
	}
	if !edit {
		notice = 0
	}
	s.fileNotice(ctx, token, chat, notice, fileSummary(a.Resource, "共")+"\n请选择要领取的内容。", keys)
	return nil
}
