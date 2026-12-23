package service

import (
	"context"
	"errors"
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

func (s *TgBotService) handleFileIntake(ctx context.Context, bot model.TgBot, cfg model.TgFileConfig, token string, u fileUpdate) error {
	m, user, chat := u.origin()
	if m == nil {
		return nil
	}
	private := m.Chat.Type == "private"
	if !private && m.Chat.Type != "group" && m.Chat.Type != "supergroup" {
		return nil
	}
	command, arg := fileCommand(m.Text, bot.Username)
	admin := slices.Contains(cfg.AdminIDs, user)
	say := func(text string) { s.fileNotice(ctx, token, chat, 0, text, nil) }
	if u.Callback == nil {
		if command == "/other" {
			return nil
		}
		// 隐藏命令只在私聊登记。群聊、重复申请和已有权限的用户一律静默。
		if command == "/apply" {
			if private && !admin {
				if arg == "" {
					return s.applyForFileUpload(ctx, bot, m.From)
				}
				joined, err := s.joinFileUpload(ctx, bot, m.From, arg)
				if err == nil && joined {
					say("通过")
				}
				return err
			}
			return nil
		}
		if private {
			if guide := privateFileGuide(m, command, user, admin); guide != "" {
				say(guide)
				return nil
			}
		} else if !admin && command == "/help" && strings.Contains(strings.Fields(m.Text)[0], "@") {
			say("请在私聊中打开分享链接领取文件。")
		}
	}
	if !admin {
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
	if cb := u.Callback; cb != nil {
		s.answerFileCallback(ctx, token, cb.ID)
		parts := strings.Split(cb.Data, ":")
		if len(parts) != 3 || parts[0] != "in" || draft.ID == 0 || parts[2] != strconv.FormatUint(uint64(draft.ID), 10) || draft.NoticeID != m.ID {
			return nil
		}
		command, arg = "/"+parts[1], ""
	}
	var appendTarget fileAccess
	var appendErr error
	if command == "/append" && draft.ID == 0 {
		appendTarget, appendErr = lookupFileShare(db, bot, arg)
		if appendErr != nil && !errors.Is(appendErr, errShareUnavailable) {
			return appendErr
		}
	}
	var warehouse model.TgWarehouse
	query := db.Where("owner_id = ? AND bot_record_id = ? AND enabled = ?", bot.OwnerID, bot.ID, true)
	if private {
		target := cfg.DefaultWarehouseID
		if draft.ID != 0 {
			target = draft.WarehouseID
		} else if appendTarget.Resource.WarehouseID != 0 {
			target = appendTarget.Resource.WarehouseID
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
		if command == "/new" || command == "/append" || command == "/list" || command == "/preview" || strings.HasPrefix(command, "/cats.") {
			if err := s.checkIntakeTarget(ctx, bot, token, warehouse); err != nil {
				if errors.Is(err, errWarehouse) {
					return nil
				}
				return err
			}
		}
	}
	if u.Callback != nil && draft.AppendTo == 0 {
		if command == "/store" {
			return s.saveDraft(ctx, bot, cfg, token, draft, false)
		}
		if strings.HasPrefix(command, "/cats.") {
			return s.pickDraftCategories(ctx, token, draft, strings.TrimPrefix(command, "/cats."))
		}
		if private && privatePublishDraft(draft) {
			switch {
			case strings.HasPrefix(command, "/to."):
				return s.pickDraftTargets(ctx, token, draft, strings.TrimPrefix(command, "/to."))
			case command == "/photos" || strings.HasPrefix(command, "/photos."):
				return s.pickDraftMainPhotos(ctx, token, draft, command)
			case command == "/caption.clear":
				return s.setDraftCaption(ctx, token, draft, "")
			}
		}
	}
	switch command {
	case "/caption":
		if !private {
			return nil
		}
		if !privatePublishDraft(draft) {
			say("请先在私聊中发送 /new 新建合集，再用 /caption 设置主帖文案。")
			return nil
		}
		if arg == "" {
			return s.showDraftCaption(ctx, token, draft)
		}
		return s.setDraftCaption(ctx, token, draft, arg)
	case "/start", "/help":
		say(fileHelp)
		return nil
	case "/list":
		var entries []struct{ Title, Code string }
		fields := "r.title"
		// 群成员也能看到 Bot 回复，只在管理员私聊中汇总分享 ID。
		if private {
			fields += ", (SELECT s.code FROM telegram_shares s WHERE s.resource_id = r.id AND s.owner_id = r.owner_id AND s.bot_record_id = r.bot_record_id ORDER BY s.id DESC LIMIT 1) AS code"
		}
		if db.Table("telegram_resources r").Select(fields).Where("r.owner_id = ? AND r.bot_record_id = ? AND r.warehouse_id = ? AND r.status <> 'draft'", bot.OwnerID, bot.ID, warehouse.ID).Order("r.updated_at DESC, r.id DESC").Limit(10).Scan(&entries).Error != nil {
			return errStorage
		}
		lines := []string{"<b>最近保存的合集</b>"}
		for _, r := range entries {
			line := html.EscapeString(fileShort(r.Title, 50))
			if private {
				if fileShareCode.MatchString(r.Code) {
					line += "\n<code>/append " + r.Code + "</code>"
				} else {
					line += "（请先在后台创建分享）"
				}
			}
			lines = append(lines, line)
		}
		if !private && len(entries) > 0 {
			lines = append(lines, "请私聊 Bot 发送 /list 获取追加命令。")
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
		if command == "/append" {
			if !fileShareCode.MatchString(arg) {
				say("请发送 /append 分享ID。复制分享链接中 start= 后面的完整内容，保留 R_ 前缀。")
				return nil
			}
			if appendErr != nil || appendTarget.Resource.WarehouseID != warehouse.ID {
				say("此仓库中找不到对应的合集，请核对 Bot 和分享 ID。")
				return nil
			}
			arg = appendTarget.Resource.Title
		}
		if arg == "" {
			arg = "新建资源合集"
		}
		if tokenInText.MatchString(arg) {
			say("请检查标题，避免包含 Bot Token。")
			return nil
		}
		if err := createDraft(db, warehouse, chat, m.From, "", arg, appendTarget.Share, &draft); err != nil {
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
		if private && u.Callback == nil {
			say("此命令不可用，请发送 /help 查看文件使用说明。")
		}
		return nil
	}
	if u.Callback != nil {
		return nil
	}
	item := m.item()
	if item.Kind == "" {
		return nil
	}
	if draft.ID == 0 && (!cfg.AutoCollect || item.Kind == "text") {
		if private {
			say("尚未收录。请先发送 /new 创建合集，再发送文件和说明，最后发送 /done 保存。")
		}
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
			if err := createDraft(db, warehouse, chat, m.From, album, title, model.TgShare{}, &draft); err != nil {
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

func createDraft(db *gorm.DB, w model.TgWarehouse, chat string, from fileUser, album, title string, target model.TgShare, d *model.TgFileDraft) error {
	return fileTransaction(db, func(tx *gorm.DB) error {
		var existing model.TgWarehouse
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND owner_id = ? AND enabled = ?", w.ID, w.OwnerID, true).Take(&existing).Error; err != nil {
			return fileResult(err)
		}
		user := strconv.FormatInt(from.ID, 10)
		if err := saveFileUploader(tx, w.OwnerID, w.BotRecordID, from); err != nil {
			return errStorage
		}
		r := model.TgResource{UploaderID: user, OwnerID: w.OwnerID, BotRecordID: w.BotRecordID, WarehouseID: w.ID, Title: fileShort(title, 128), Status: "draft"}
		if tx.Create(&r).Error != nil {
			return errStorage
		}
		*d = model.TgFileDraft{OwnerID: w.OwnerID, BotRecordID: w.BotRecordID, WarehouseID: w.ID, ResourceID: r.ID, SourceChatID: chat, UserID: user, Album: album, AppendTo: target.ResourceID, AppendCode: target.Code}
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
	c, code, retry := fileCall[groupChat](ctx, s.client, token, "getChat", map[string]any{"chat_id": id})
	if code == http.StatusTooManyRequests {
		return telegramRateLimit(retry)
	}
	if code == 0 || code >= 500 {
		return errGroupBusy
	}
	_, visibility := c.address()
	if code != http.StatusOK || id != c.ID || visibility != "private" || (c.Type != "group" && c.Type != "supergroup") {
		return invalid()
	}
	botID, _ := strconv.ParseInt(bot.BotID, 10, 64)
	member, code, retry := fileCall[groupMember](ctx, s.client, token, "getChatMember", map[string]int64{"user_id": botID, "chat_id": id})
	if code == http.StatusTooManyRequests {
		return telegramRateLimit(retry)
	}
	if code == 0 || code >= 500 {
		return errGroupBusy
	}
	if code != http.StatusOK || member.User.ID != botID || (member.Status != "creator" && member.Status != "administrator") {
		return invalid()
	}
	return nil
}
