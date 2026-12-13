package service

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const fileHelp = "<b>文件收录</b>\n\n/new 标题　创建合集\n/title 新标题　修改标题\n/preview　查看目录\n/done　保存并分享\n/cancel　取消收录\n/list　查看最近合集\n/append 编号　追加文件"

func (s *TgBotService) handleFileIntake(ctx context.Context, bot model.TgBot, cfg model.TgFileConfig, token string, u fileUpdate) error {
	m, user, chat := u.origin()
	if m == nil || !slices.Contains(cfg.AdminIDs, user) {
		return nil
	}
	private := m.Chat.Type == "private"
	if !private && m.Chat.Type != "group" && m.Chat.Type != "supergroup" {
		return nil
	}
	db := s.db.WithContext(ctx)
	// 同一管理员在不同群、不同 Bot 中的手动收录互不影响。
	var draft model.TgFileDraft
	session := func(album string) error {
		draft = model.TgFileDraft{}
		return db.Where("owner_id = ? AND bot_record_id = ? AND source_chat_id = ? AND user_id = ? AND album = ?", bot.OwnerID, bot.ID, chat, user, album).Limit(1).Find(&draft).Error
	}
	if err := session(""); err != nil {
		return errStorage
	}
	command, arg := fileCommand(m.Text, bot.Username)
	if cb := u.Callback; cb != nil {
		s.answerFileCallback(ctx, token, cb.ID)
		parts := strings.Split(cb.Data, ":")
		if len(parts) != 3 || parts[0] != "in" || draft.ID == 0 || parts[2] != strconv.FormatUint(uint64(draft.ID), 10) || draft.NoticeID != m.ID {
			return nil
		}
		command, arg = "/"+parts[1], ""
	}
	say := func(text string) { s.fileNotice(ctx, token, chat, 0, text, nil) }
	var warehouse model.TgWarehouse
	query := db.Where("owner_id = ? AND bot_record_id = ? AND enabled = ?", bot.OwnerID, bot.ID, true)
	if private {
		target := cfg.DefaultWarehouseID
		if draft.ID != 0 {
			target = draft.WarehouseID
		}
		if command == "/append" && draft.ID == 0 {
			id, _ := strconv.ParseUint(arg, 10, 64)
			var r model.TgResource
			if db.Where("owner_id = ? AND bot_record_id = ? AND id = ? AND status <> 'draft'", bot.OwnerID, bot.ID, id).Limit(1).Find(&r).Error != nil {
				return errStorage
			}
			if r.ID == 0 {
				say("未找到可追加的合集。")
				return nil
			}
			target = r.WarehouseID
		}
		query = query.Where("id = ?", target)
	} else {
		query = query.Where("chat_id = ?", chat)
	}
	if query.Limit(1).Find(&warehouse).Error != nil {
		return errStorage
	}
	if warehouse.ID == 0 {
		if private {
			say("请在后台选择已启用的私密仓库。")
		}
		return nil
	}
	if draft.ID != 0 && draft.WarehouseID != warehouse.ID {
		return nil
	}
	// 群组改为公开时，停止在群内展示目录、生成链接和收录新消息。
	if !private {
		if _, visibility := m.Chat.address(); visibility != "private" {
			return disableFileWarehouses(db, bot.OwnerID, bot.ID, []string{chat})
		}
		if command == "/new" || command == "/append" || command == "/list" || command == "/preview" {
			if err := s.checkIntakeTarget(ctx, bot, token, warehouse); err != nil {
				if errors.Is(err, errWarehouse) {
					return nil
				}
				return err
			}
		}
	}
	switch command {
	case "/start", "/help":
		say(fileHelp)
		return nil
	case "/list":
		var entries []model.TgResource
		if db.Where("owner_id = ? AND bot_record_id = ? AND warehouse_id = ? AND status <> 'draft'", bot.OwnerID, bot.ID, warehouse.ID).Order("updated_at DESC").Limit(10).Find(&entries).Error != nil {
			return errStorage
		}
		lines := []string{"<b>最近保存的合集</b>"}
		for _, r := range entries {
			lines = append(lines, fmt.Sprintf("%d　%s", r.ID, html.EscapeString(fileShort(r.Title, 50))))
		}
		if len(entries) == 0 {
			lines = append(lines, "暂无已保存的合集。")
		}
		say(strings.Join(lines, "\n"))
		return nil
	case "/new", "/append":
		if draft.ID != 0 {
			say("已有收录中的合集，请先保存或取消。")
			return nil
		}
		var target uint
		if command == "/append" {
			id, _ := strconv.ParseUint(arg, 10, 64)
			var r model.TgResource
			if db.Where("owner_id = ? AND bot_record_id = ? AND warehouse_id = ? AND id = ? AND status <> 'draft'", bot.OwnerID, bot.ID, warehouse.ID, id).Limit(1).Find(&r).Error != nil {
				return errStorage
			}
			if r.ID == 0 {
				say("请填写此仓库内已保存的合集编号。")
				return nil
			}
			target, arg = r.ID, r.Title
		}
		if arg == "" {
			arg = "新建资源合集"
		}
		if tokenInText.MatchString(arg) {
			say("请检查标题，避免包含 Bot Token。")
			return nil
		}
		if err := createDraft(db, warehouse, chat, user, "", arg, target, &draft); err != nil {
			return err
		}
		return s.showDraft(ctx, token, draft, false)
	case "/cancel", "/done", "/preview", "/title":
		if draft.ID == 0 {
			say("没有正在收录的合集，请先发送 /new。")
			return nil
		}
		switch command {
		case "/cancel":
			if err := fileTransaction(db, func(tx *gorm.DB) error { return deleteResourceIndex(tx, bot.OwnerID, draft.ResourceID) }); err != nil {
				return err
			}
			s.fileNotice(ctx, token, chat, draft.NoticeID, "已取消收录，仓库中的原始消息仍然保留。", nil)
			return nil
		case "/done":
			return s.finishDraft(ctx, bot, cfg, token, draft)
		case "/title":
			if draft.AppendTo != 0 || arg == "" || tokenInText.MatchString(arg) {
				say("使用 /title 新标题 修改新建合集的名称。")
				return nil
			}
			if db.Model(&model.TgResource{}).Where("id = ? AND owner_id = ? AND status = 'draft'", draft.ResourceID, bot.OwnerID).Update("title", fileShort(arg, 128)).Error != nil {
				return errStorage
			}
		}
		return s.showDraft(ctx, token, draft, command == "/preview")
	case "":
	default:
		return nil
	}
	if u.Callback != nil || draft.ID == 0 && !cfg.AutoCollect {
		return nil
	}
	item := m.item()
	if item.Kind == "" || draft.ID == 0 && item.Kind == "text" {
		return nil
	}
	if m.Protected || tokenInText.MatchString(item.Text+" "+item.Caption+" "+item.FileName) {
		say("已跳过受保护或含有敏感信息的消息。")
		return nil
	}
	var duplicate int64
	if db.Model(&model.TgResourceItem{}).Where("bot_record_id = ? AND source_chat_id = ? AND source_message_id = ?", bot.ID, chat, m.ID).Count(&duplicate).Error != nil {
		return errStorage
	}
	if duplicate > 0 {
		return nil
	}
	if private {
		// 私聊资料转存前重新判断目的群是否仍为私密，避免旧授权造成误发。
		if err := s.checkIntakeTarget(ctx, bot, token, warehouse); err != nil {
			if errors.Is(err, errWarehouse) {
				say("仓库权限或可见性已变化，已停止转存。请重新核验。")
				return nil
			}
			return err
		}
	}
	if draft.ID == 0 {
		album := "single-" + strconv.FormatInt(m.ID, 10)
		if item.MediaGroupID != "" {
			album = "group-" + item.MediaGroupID
		}
		if err := session(album); err != nil {
			return errStorage
		}
		if draft.ID == 0 {
			title := fileLabel(item)
			if item.MediaGroupID != "" && item.Caption == "" {
				title = "媒体合集"
			}
			if err := createDraft(db, warehouse, chat, user, album, title, 0, &draft); err != nil {
				return err
			}
		}
	}
	item.OwnerID, item.BotRecordID, item.ResourceID = bot.OwnerID, bot.ID, draft.ResourceID
	item.ChatID, item.MessageID = warehouse.ChatID, m.ID
	if private {
		copied, code, retry := fileCall[struct {
			ID int64 `json:"message_id"`
		}](ctx, s.client, token, "copyMessage", map[string]any{"from_chat_id": m.Chat.ID, "chat_id": warehouse.ChatID, "message_id": m.ID})
		if code == 429 {
			waitFile(ctx, time.Duration(max(retry, 1))*time.Second)
			return errGroupBusy
		}
		if code == 0 || code >= 500 {
			return errGroupBusy
		}
		if code != 200 || copied.ID == 0 {
			say("这条消息未能转存，已跳过。请确认仓库权限后重新发送。")
			return nil
		}
		item.MessageID = copied.ID
	}
	err := fileTransaction(db, func(tx *gorm.DB) error {
		var r model.TgResource
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("owner_id = ? AND id = ? AND status = 'draft'", bot.OwnerID, draft.ResourceID).Take(&r).Error; e != nil {
			return fileResult(e)
		}
		var last int
		if tx.Model(&model.TgResourceItem{}).Where("resource_id = ?", r.ID).Select("COALESCE(MAX(position), 0)").Scan(&last).Error != nil {
			return errStorage
		}
		item.Position = last + 1
		if tx.Create(&item).Error != nil {
			return errStorage
		}
		if item.Kind != "text" {
			r.FileCount++
			r.TotalSize += item.FileSize
		}
		if tx.Model(&r).Select("FileCount", "TotalSize", "UpdatedAt").Updates(&r).Error != nil {
			return errStorage
		}
		return mutationResult(tx.Model(&draft).Update("updated_at", time.Now().UTC()))
	})
	if err != nil {
		return err
	}
	if strings.HasPrefix(draft.Album, "single-") {
		return s.finishDraft(ctx, bot, cfg, token, draft)
	}
	return nil
}

func createDraft(db *gorm.DB, w model.TgWarehouse, chat, user, album, title string, target uint, d *model.TgFileDraft) error {
	return fileTransaction(db, func(tx *gorm.DB) error {
		var existing model.TgWarehouse
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND owner_id = ? AND enabled = ?", w.ID, w.OwnerID, true).Take(&existing).Error; err != nil {
			return fileResult(err)
		}
		r := model.TgResource{OwnerID: w.OwnerID, BotRecordID: w.BotRecordID, WarehouseID: w.ID, Title: fileShort(title, 128), Status: "draft"}
		if tx.Create(&r).Error != nil {
			return errStorage
		}
		*d = model.TgFileDraft{OwnerID: w.OwnerID, BotRecordID: w.BotRecordID, WarehouseID: w.ID, ResourceID: r.ID, SourceChatID: chat, UserID: user, Album: album, AppendTo: target}
		return fileResult(tx.Create(d).Error)
	})
}

func (s *TgBotService) checkIntakeTarget(ctx context.Context, bot model.TgBot, token string, w model.TgWarehouse) error {
	invalid := func() error {
		if err := disableFileWarehouses(s.db.WithContext(ctx), bot.OwnerID, bot.ID, []string{w.ChatID}); err != nil {
			return err
		}
		return errWarehouse
	}
	id, _ := strconv.ParseInt(w.ChatID, 10, 64)
	c, code := telegramCall[groupChat](ctx, s.client, token, "getChat", map[string]any{"chat_id": id})
	if code == 0 || code >= 500 || code == 429 {
		return errGroupBusy
	}
	_, visibility := c.address()
	if code != http.StatusOK || id != c.ID || visibility != "private" || (c.Type != "group" && c.Type != "supergroup") {
		return invalid()
	}
	botID, _ := strconv.ParseInt(bot.BotID, 10, 64)
	member, code := telegramCall[groupMember](ctx, s.client, token, "getChatMember", map[string]int64{"user_id": botID, "chat_id": id})
	if code == 0 || code >= 500 || code == 429 {
		return errGroupBusy
	}
	if code != http.StatusOK || member.User.ID != botID || (member.Status != "creator" && member.Status != "administrator") {
		return invalid()
	}
	return nil
}
