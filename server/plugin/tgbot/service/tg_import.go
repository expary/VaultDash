package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	res "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"gorm.io/gorm"
)

// ImportTgMessages registers messages already stored in the bound warehouse. Telegram
// media bytes stay in the warehouse. copyMessage gives the managed Bot a file_id.
func (s *TgBotService) ImportTgMessages(ctx context.Context, a UploadActor, in request.TgImportMessagesReq) (res.TgImportInfo, error) {
	var out res.TgImportInfo
	if !requestPattern.MatchString(in.RequestID) || len(in.Messages) == 0 || len(in.Messages) > 1000 || tokenInText.MatchString(in.Title+" "+in.Description+" "+in.Caption) || len(utf16.Encode([]rune(in.Caption))) > 1024 {
		return out, errors.New("请检查请求编号、标题和消息列表")
	}
	autoShare := in.AutoShare == nil || *in.AutoShare
	w, bot, err := s.uploadTarget(ctx, a, in.WarehouseID, autoShare)
	if err != nil {
		return out, err
	}
	id, raw, err := s.openToken(bot.SealedToken)
	defer clear(raw)
	if err != nil || id != bot.BotID {
		return out, errToken
	}
	db := s.db.WithContext(ctx)
	var existing model.TgImportTask
	if db.Where("owner_id = ? AND key_id = ? AND request_id = ?", a.OwnerID, a.KeyID, in.RequestID).Take(&existing).Error == nil {
		if existing.Status != "success" {
			return out, errors.New("同一请求正在导入或已经失败，请查询后重试")
		}
		return s.importInfo(ctx, a, existing.ResourceID)
	}
	if in.TargetIDs != nil {
		var n int64
		if publishScope(db.Model(&model.TgPublishTarget{}), a.OwnerID, bot.ID).Where("id IN ? AND enabled = ?", in.TargetIDs, true).Count(&n).Error != nil || int(n) != len(in.TargetIDs) {
			return out, errors.New("请指定同一个 Bot 下已启用的发布目标")
		}
	}
	if in.AutoPublish && len(in.Categories) == 0 && len(in.TargetIDs) == 0 {
		return out, errors.New("自动发布需要明确指定分类或发布目标")
	}
	if in.ScheduledAt != nil && (!in.AutoPublish || !in.ScheduledAt.After(time.Now())) {
		return out, errors.New("定时发布需要开启自动发布并选择未来时间")
	}
	var cfg model.TgFileConfig
	if autoShare && db.Where("owner_id = ? AND bot_record_id = ? AND enabled = ?", a.OwnerID, bot.ID, true).Take(&cfg).Error != nil {
		return out, errUploadAccess
	}
	task := model.TgImportTask{OwnerID: a.OwnerID, BotRecordID: bot.ID, WarehouseID: w.ID, KeyID: a.KeyID, RequestID: in.RequestID, Title: strings.TrimSpace(in.Title), Status: "sending"}
	if db.Create(&task).Error != nil {
		return out, errStorage
	}
	rollback := func(e error) (res.TgImportInfo, error) { db.Delete(&task); return out, e }
	items := make([]model.TgResourceItem, 0, len(in.Messages))
	seen := make(map[int64]bool, len(in.Messages))
	var total int64
	for pos, ref := range in.Messages {
		if seen[ref.MessageID] {
			return rollback(errors.New("消息编号不能重复"))
		}
		seen[ref.MessageID] = true
		msg, code, _ := fileCall[fileMessage](ctx, s.client, string(raw), "copyMessage", map[string]any{"chat_id": w.ChatID, "from_chat_id": w.ChatID, "message_id": ref.MessageID})
		if code != http.StatusOK || msg.ID <= 0 {
			return rollback(errors.New("无法读取仓库消息，请核对消息编号和 Bot 权限"))
		}
		item := msg.item()
		if item.Kind == "" || item.FileID == "" {
			return rollback(errors.New("消息不包含可入库的媒体"))
		}
		item.OwnerID, item.BotRecordID = a.OwnerID, bot.ID
		item.Position, item.ResourceID = pos+1, 0
		item.SourceChatID, item.SourceMessageID = w.ChatID, ref.MessageID
		item.ChatID, item.MessageID, item.ID = w.ChatID, msg.ID, 0
		if ref.MediaGroupID != "" {
			item.MediaGroupID = ref.MediaGroupID
		}
		items = append(items, item)
		total += item.FileSize
		_, _, _ = fileCall[json.RawMessage](ctx, s.client, string(raw), "deleteMessage", map[string]any{"chat_id": w.ChatID, "message_id": msg.ID})
	}
	resource := model.TgResource{OwnerID: a.OwnerID, BotRecordID: bot.ID, WarehouseID: w.ID, Title: in.Title, Description: in.Description, Status: "ready", FileCount: len(items), TotalSize: total}
	err = fileTransaction(db, func(tx *gorm.DB) error {
		if e := tx.Create(&resource).Error; e != nil {
			return e
		}
		for i := range items {
			items[i].ResourceID = resource.ID
		}
		if e := tx.CreateInBatches(items, 35).Error; e != nil {
			return e
		}
		if autoShare {
			share, e := createDefaultShare(tx, cfg, resource.ID)
			if e != nil {
				return e
			}
			task.ShareID = share.ID
		}
		if len(in.Categories) > 0 || len(in.TargetIDs) > 0 || in.MainPhotoCount > 0 || in.Caption != "" {
			options := publishUploadOptions{TargetIDs: in.TargetIDs, MainPhotoCount: in.MainPhotoCount, Caption: in.Caption}
			if e := prepareUploadPublish(tx, resource, publishTagsForImport(tx, a.OwnerID, bot.ID, in.Categories), in.AutoPublish, in.ScheduledAt, options); e != nil {
				return e
			}
		}
		return tx.Model(&task).Updates(map[string]any{"status": "success", "resource_id": resource.ID, "share_id": task.ShareID, "last_error": ""}).Error
	})
	if err != nil {
		return out, err
	}
	return s.importInfo(ctx, a, resource.ID)
}

func publishTagsForImport(db *gorm.DB, owner, bot uint, names []string) []uint {
	if len(names) == 0 {
		return nil
	}
	cats, _ := publishCategories(db, owner, []uint{bot})
	return publishTags(cats[bot], "", "", names)
}

func (s *TgBotService) importInfo(ctx context.Context, a UploadActor, id uint) (res.TgImportInfo, error) {
	var r model.TgResource
	if s.db.WithContext(ctx).Where("owner_id = ? AND id = ?", a.OwnerID, id).Take(&r).Error != nil {
		return res.TgImportInfo{}, errUploadAccess
	}
	var b model.TgBot
	s.db.Select("username").Where("id = ? AND owner_id = ?", r.BotRecordID, a.OwnerID).Take(&b)
	var sh model.TgShare
	s.db.Where("resource_id = ? AND owner_id = ? AND enabled = ?", id, a.OwnerID, true).Order("id desc").Take(&sh)
	return res.TgImportInfo{ResourceID: id, Title: r.Title, FileCount: r.FileCount, TotalSize: r.TotalSize, ShareURL: shareURL(b.Username, sh.Code)}, nil
}
