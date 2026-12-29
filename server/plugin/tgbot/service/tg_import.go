package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	res "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ImportTgMessages 只接受绑定仓库内的消息。成功重放不再次访问 Telegram 或创建分享。
func (s *TgBotService) ImportTgMessages(ctx context.Context, a UploadActor, in request.TgImportMessagesReq) (out res.TgImportInfo, err error) {
	in.Title = strings.TrimSpace(in.Title)
	if !requestPattern.MatchString(in.RequestID) || in.Title == "" || len([]rune(in.Title)) > 128 || len([]rune(in.Description)) > 1000 ||
		len(in.Messages) == 0 || len(in.Messages) > 1000 || tokenInText.MatchString(in.Title+" "+in.Description+" "+in.Caption) ||
		len(utf16.Encode([]rune(in.Caption))) > 1024 || in.MainPhotoCount < 0 || in.MainPhotoCount > 10 ||
		in.TargetIDs != nil && len(in.TargetIDs) == 0 {
		return out, errors.New("请检查请求编号、标题、发布选项和消息列表")
	}
	sources := make(map[int64]bool, len(in.Messages))
	for _, ref := range in.Messages {
		if ref.MessageID <= 0 || sources[ref.MessageID] || len([]rune(ref.MediaGroupID)) > 80 {
			return out, errors.New("消息编号必须为不重复的正整数，分组标识最多 80 个字符")
		}
		sources[ref.MessageID] = true
	}
	autoShare := in.AutoShare == nil || *in.AutoShare
	in.AutoShare = &autoShare
	// 人工核对编号只针对一次转发，不属于原始清单。
	confirm := in.ConfirmForward
	in.ConfirmForward = 0
	w, bot, err := s.uploadTarget(ctx, a, in.WarehouseID, autoShare)
	if err != nil {
		return out, err
	}
	body, err := json.Marshal(in)
	if err != nil {
		return out, errors.New("请检查导入参数")
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(body))
	db := s.db.WithContext(ctx)
	var task model.TgImportTask
	found := db.Where("owner_id = ? AND bot_record_id = ? AND key_id = ? AND request_id = ?", a.OwnerID, bot.ID, a.KeyID, in.RequestID).Limit(1).Find(&task)
	if found.Error != nil {
		return out, errStorage
	}
	if found.RowsAffected > 0 {
		if task.WarehouseID != w.ID || task.Manifest != digest {
			return out, errors.New("请求编号已使用，导入清单不一致或旧记录无法核对")
		}
		if task.Status == "success" {
			return importInfo(db, task, bot.Username)
		}
	}
	if task.PendingSourceID != 0 {
		if task.NextAt != nil && task.NextAt.After(time.Now()) {
			return out, errImportBusy
		}
		if confirm == 0 || confirm != task.ForwardAttempt {
			return out, unconfirmedImport(task.PendingSourceID, task.ForwardAttempt)
		}
	} else if confirm != 0 {
		return out, errors.New("当前没有待核对的转发，请移除 confirmForward 后重试")
	}
	// 已核对过原清单的任务可跨过预约时刻续跑。入队时会取入库和预约时间中较晚者。
	tags, err := validateImportPublish(db, a.OwnerID, bot.ID, in, task.ID != 0)
	if err != nil {
		return out, err
	}
	id, raw, err := s.openToken(bot.SealedToken)
	defer clear(raw)
	if err != nil || id != bot.BotID {
		return out, errToken
	}
	if task.ID == 0 {
		task = model.TgImportTask{OwnerID: a.OwnerID, BotRecordID: bot.ID, WarehouseID: w.ID, KeyID: a.KeyID, RequestID: in.RequestID, Manifest: digest, Title: in.Title, Status: "queued"}
		if db.Clauses(clause.OnConflict{DoNothing: true}).Create(&task).Error != nil {
			return out, errStorage
		}
	}
	if !claimImport(db, &task) {
		return out, errImportBusy
	}
	// 断开请求也要释放租约。提交结果不明时，只能改写仍由本次持有的任务。
	defer func() {
		if err != nil {
			releaseImport(ctx, s.db, task, err)
		}
	}()
	token := string(raw)
	if task.PendingMessageID != 0 {
		if task.PendingChatID != w.ChatID || sources[task.PendingMessageID] {
			return out, errUploadAccess
		}
		if err = s.clearImportCopy(ctx, task, token, true); err != nil {
			return out, err
		}
	}
	if err = s.checkIntakeTarget(ctx, bot, token, w); err != nil {
		return out, err
	}
	items, err := s.importMedia(ctx, task, w.ChatID, token, in.Messages, sources)
	if err != nil {
		return out, err
	}
	if err = finishImport(db, a, &task, w, in, items, tags); err != nil {
		return out, err
	}
	return importInfo(db, task, bot.Username)
}

func validateImportPublish(db *gorm.DB, owner, bot uint, in request.TgImportMessagesReq, resuming bool) ([]uint, error) {
	if in.TargetIDs != nil {
		if len(in.TargetIDs) == 0 || len(in.TargetIDs) > 100 {
			return nil, errors.New("请指定 1 至 100 个发布目标，按分类匹配时请省略 targetIds")
		}
		var n int64
		if publishScope(db.Model(&model.TgPublishTarget{}), owner, bot).Where("id IN ? AND enabled = ?", in.TargetIDs, true).Count(&n).Error != nil {
			return nil, errStorage
		}
		if int(n) != len(in.TargetIDs) {
			return nil, errors.New("请指定同一个 Bot 下已启用且不重复的发布目标编号")
		}
	}
	if in.AutoPublish && len(in.Categories) == 0 && len(in.TargetIDs) == 0 {
		return nil, errors.New("自动发布需要明确指定分类或发布目标")
	}
	if in.ScheduledAt != nil && (!in.AutoPublish || !resuming && !in.ScheduledAt.After(time.Now())) {
		return nil, errors.New("定时发布需要开启自动发布并选择未来时间")
	}
	if len(in.Categories) == 0 {
		return nil, nil
	}
	cats, err := publishCategories(db, owner, []uint{bot})
	if err != nil {
		return nil, err
	}
	tags := publishTags(cats[bot], "", "", in.Categories)
	if len(tags) != len(in.Categories) {
		return nil, errors.New("请检查分类是否重复或未在该 Bot 中创建")
	}
	return tags, nil
}

func finishImport(db *gorm.DB, a UploadActor, task *model.TgImportTask, w model.TgWarehouse, in request.TgImportMessagesReq, items []model.TgResourceItem, tags []uint) error {
	resource := model.TgResource{OwnerID: a.OwnerID, BotRecordID: task.BotRecordID, WarehouseID: w.ID, Title: in.Title, Description: in.Description, Status: "ready", FileCount: len(items)}
	for i := range items {
		resource.TotalSize += items[i].FileSize
	}
	return fileTransaction(db, func(tx *gorm.DB) error {
		var warehouse model.TgWarehouse
		if tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND owner_id = ? AND enabled = ? AND bot_record_id = ? AND chat_id = ?", w.ID, a.OwnerID, true, task.BotRecordID, w.ChatID).Take(&warehouse).Error != nil || !a.valid(tx, w.ID) {
			return errUploadAccess
		}
		if tx.Create(&resource).Error != nil {
			return errStorage
		}
		for i := range items {
			items[i].ResourceID = resource.ID
		}
		if tx.CreateInBatches(items, 35).Error != nil {
			return errStorage
		}
		if *in.AutoShare {
			var cfg model.TgFileConfig
			if tx.Where("owner_id = ? AND bot_record_id = ? AND enabled = ?", a.OwnerID, task.BotRecordID, true).Take(&cfg).Error != nil {
				return errUploadAccess
			}
			share, err := createDefaultShare(tx, cfg, resource.ID)
			if err != nil {
				return err
			}
			task.ShareID = share.ID
		}
		if len(tags) > 0 || len(in.TargetIDs) > 0 || in.MainPhotoCount > 0 || in.Caption != "" {
			options := publishUploadOptions{TargetIDs: in.TargetIDs, MainPhotoCount: in.MainPhotoCount, Caption: in.Caption}
			if err := prepareUploadPublish(tx, resource, tags, in.AutoPublish, in.ScheduledAt, options); err != nil {
				return err
			}
		}
		if tx.Where("task_id = ? AND owner_id = ? AND bot_record_id = ?", task.ID, task.OwnerID, task.BotRecordID).Delete(&model.TgImportItem{}).Error != nil {
			return errStorage
		}
		task.ResourceID = resource.ID
		return mutationResult(importLease(tx, *task).Updates(map[string]any{"status": "success", "lease": "", "next_at": nil, "resource_id": resource.ID, "share_id": task.ShareID, "last_error": ""}))
	})
}

func importInfo(db *gorm.DB, task model.TgImportTask, username string) (res.TgImportInfo, error) {
	var r model.TgResource
	if err := db.Where("owner_id = ? AND bot_record_id = ? AND warehouse_id = ? AND id = ?", task.OwnerID, task.BotRecordID, task.WarehouseID, task.ResourceID).Take(&r).Error; err != nil {
		return res.TgImportInfo{}, fileResult(err)
	}
	out := res.TgImportInfo{ResourceID: r.ID, Title: r.Title, FileCount: r.FileCount, TotalSize: r.TotalSize}
	if task.ShareID != 0 && r.Status == "ready" {
		var sh model.TgShare
		if db.Where("id = ? AND resource_id = ? AND owner_id = ? AND bot_record_id = ? AND enabled = ?", task.ShareID, r.ID, task.OwnerID, task.BotRecordID, true).Limit(1).Find(&sh).Error != nil {
			return res.TgImportInfo{}, errStorage
		}
		if canReceiveShare(sh) && (sh.MaxClaims == 0 || sh.Claims < sh.MaxClaims) {
			out.ShareURL = shareURL(username, sh.Code)
		}
	}
	return out, nil
}
