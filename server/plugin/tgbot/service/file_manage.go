package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	res "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	errWarehouse   = errors.New("请确认仓库为私密群组，且 Bot 仍是群管理员")
	errStale       = errors.New("合集内容已变更，请重新打开后再编辑")
	errPolicy      = errors.New("请检查分享规则，关注条件不能指向文件仓库")
	errInUse       = errors.New("仓库仍被使用，请先修改默认仓库或移除关联的合集")
	errBotOccupied = errors.New("该 Bot 已被文件仓库占用，请先解绑或选择其他 Bot")
)

func fileResult(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errMissing
	}
	return errStorage
}

// 不向客户端返回数据库、网络或 Telegram 原始错误。
func fileTransaction(db *gorm.DB, fn func(tx *gorm.DB) error) error {
	var reason error
	err := db.Transaction(func(tx *gorm.DB) error { reason = fn(tx); return reason })
	if reason != nil {
		return reason
	}
	return fileResult(err)
}

func randomFileCode() string {
	var b [18]byte
	_, _ = rand.Read(b[:])
	return "R_" + base64.RawURLEncoding.EncodeToString(b[:])
}

func createDefaultShare(tx *gorm.DB, cfg model.TgFileConfig, resourceID uint) (model.TgShare, error) {
	share := model.TgShare{OwnerID: cfg.OwnerID, BotRecordID: cfg.BotRecordID, ResourceID: resourceID, Code: randomFileCode(), Enabled: true, Mode: cfg.Mode, Protect: cfg.Protect, RequiredChatID: cfg.RequiredChatID, MaxClaims: cfg.MaxClaims}
	if cfg.ExpireHours > 0 {
		expires := time.Now().UTC().Add(time.Duration(cfg.ExpireHours) * time.Hour)
		share.ExpiresAt = &expires
	}
	err := tx.Create(&share).Error
	return share, fileResult(err)
}

func validTelegramNumber(value string) bool {
	n, err := strconv.ParseInt(value, 10, 64)
	return err == nil && n > 0 && n < 1<<52 && strconv.FormatInt(n, 10) == value
}

func validateRequiredChat(db *gorm.DB, owner uint, chat string) error {
	if chat == "" {
		return nil
	}
	if !strings.HasPrefix(chat, "-") || !validTelegramNumber(chat[1:]) {
		return errPolicy
	}
	var count int64
	if db.Model(&model.TgWarehouse{}).Where("owner_id = ? AND chat_id = ?", owner, chat).Count(&count).Error != nil {
		return errStorage
	}
	if count > 0 {
		return errPolicy
	}
	return nil
}

// 只暂停已确认不符合要求的仓库。核验超时保留原设置，恢复后由管理员重新启用。
func disableFileWarehouses(db *gorm.DB, owner, botID uint, chats []string) error {
	if len(chats) == 0 {
		return nil
	}
	return fileResult(db.Model(&model.TgWarehouse{}).Where("owner_id = ? AND bot_record_id = ? AND chat_id IN ? AND enabled = ?", owner, botID, chats, true).Update("enabled", false).Error)
}

func (s *TgBotService) verifyPrivateGroup(ctx context.Context, owner, botID uint, chatID string) error {
	if !strings.HasPrefix(chatID, "-") || !validTelegramNumber(chatID[1:]) {
		return errWarehouse
	}
	result, err := s.VerifyTgBotGroup(ctx, owner, botID, chatID)
	if err != nil {
		return err
	}
	for _, g := range result.Groups {
		if g.ChatID == chatID && (g.Type == "group" || g.Type == "supergroup") && g.Visibility == "private" && (g.Role == "administrator" || g.Role == "creator") {
			return nil
		}
	}
	return errWarehouse
}

func (s *TgBotService) CreateTgWarehouse(ctx context.Context, owner uint, in request.TgWarehouseReq) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.ID != 0 || in.Name == "" || tokenInText.MatchString(in.Name) {
		return errors.New("请检查仓库名称")
	}
	db := s.db.WithContext(ctx)
	checkBinding := func(tx *gorm.DB) error {
		var destinations int64
		if tx.Model(&model.TgPublishTarget{}).Where("chat_id = ? OR discussion_id = ?", in.ChatID, in.ChatID).Count(&destinations).Error != nil {
			return errStorage
		}
		if destinations != 0 {
			return errPublishWarehouse
		}
		occupied, err := occupiedBots(tx, owner, []uint{in.BotRecordID})
		if err != nil {
			return err
		}
		if occupied[in.BotRecordID] {
			return errBotOccupied
		}
		return nil
	}
	// 已占用时直接拒绝，避免重复调用 Telegram。核验返回后在 Bot 行锁内再次检查。
	if err := checkBinding(db); err != nil {
		return err
	}
	if err := s.verifyPrivateGroup(ctx, owner, in.BotRecordID, in.ChatID); err != nil {
		return err
	}
	return fileTransaction(db, func(tx *gorm.DB) error {
		var bot model.TgBot
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("owner_id = ? AND id = ?", owner, in.BotRecordID).First(&bot).Error; err != nil {
			return fileResult(err)
		}
		if err := checkBinding(tx); err != nil {
			return err
		}
		for _, table := range []any{&model.TgShare{}, &model.TgFileConfig{}} {
			var count int64
			if tx.Model(table).Where("owner_id = ? AND required_chat_id = ?", owner, in.ChatID).Count(&count).Error != nil {
				return errStorage
			}
			if count > 0 {
				return errPolicy
			}
		}
		entry := model.TgWarehouse{OwnerID: owner, BotRecordID: in.BotRecordID, ChatID: in.ChatID, Name: in.Name, Enabled: in.Enabled, VerifiedAt: time.Now().UTC()}
		if tx.Create(&entry).Error != nil {
			return errors.New("绑定失败，请确认该群组尚未绑定")
		}
		return nil
	})
}

func (s *TgBotService) VerifyTgWarehouse(ctx context.Context, owner, id uint) error {
	var w model.TgWarehouse
	db := s.db.WithContext(ctx)
	if err := db.Where("id = ? AND owner_id = ?", id, owner).First(&w).Error; err != nil {
		return fileResult(err)
	}
	err := s.verifyPrivateGroup(ctx, owner, w.BotRecordID, w.ChatID)
	if err != nil {
		return err
	}
	return mutationResult(db.Model(&w).Where("owner_id = ?", owner).Update("verified_at", time.Now().UTC()))
}

func (s *TgBotService) UpdateTgWarehouse(ctx context.Context, owner uint, in request.TgWarehouseReq) error {
	name := strings.TrimSpace(in.Name)
	if name == "" || tokenInText.MatchString(name) {
		return errors.New("请检查仓库名称")
	}
	db := s.db.WithContext(ctx)
	var w model.TgWarehouse
	if err := db.Where("id = ? AND owner_id = ? AND bot_record_id = ? AND chat_id = ?", in.ID, owner, in.BotRecordID, in.ChatID).First(&w).Error; err != nil {
		return fileResult(err)
	}
	changes := map[string]any{"enabled": in.Enabled, "name": name}
	if in.Enabled && !w.Enabled {
		if err := s.verifyPrivateGroup(ctx, owner, w.BotRecordID, w.ChatID); err != nil {
			return err
		}
		changes["verified_at"] = time.Now().UTC()
	}
	return fileTransaction(db, func(tx *gorm.DB) error {
		if !in.Enabled {
			var count int64
			if tx.Model(&model.TgFileConfig{}).Where("default_warehouse_id = ? AND enabled = ?", w.ID, true).Count(&count).Error != nil {
				return errStorage
			}
			if count != 0 {
				return errInUse
			}
			if err := checkWarehouseUploads(tx, w); err != nil {
				return err
			}
		}
		return mutationResult(tx.Model(&w).Where("owner_id = ?", owner).Updates(changes))
	})
}

func (s *TgBotService) DeleteTgWarehouse(ctx context.Context, owner, id uint) error {
	return fileTransaction(s.db.WithContext(ctx), func(tx *gorm.DB) error {
		var w model.TgWarehouse
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("owner_id = ? AND id = ?", owner, id).First(&w).Error; err != nil {
			return fileResult(err)
		}
		var count int64
		if tx.Model(&model.TgResource{}).Where("warehouse_id = ?", id).Count(&count).Error != nil {
			return errStorage
		}
		if count > 0 {
			return errInUse
		}
		cfg := tx.Model(&model.TgFileConfig{}).Where("default_warehouse_id = ? AND owner_id = ?", id, owner)
		if cfg.Session(&gorm.Session{}).Where("enabled = ?", true).Count(&count).Error != nil {
			return errStorage
		}
		if count > 0 {
			return errInUse
		}
		if cfg.Update("default_warehouse_id", 0).Error != nil {
			return errStorage
		}
		if err := checkWarehouseUploads(tx, w); err != nil {
			return err
		}
		// 自动收录尚未创建草稿时也可能留下待核对记录，随原仓库解绑清理。
		if err := tx.Where("owner_id = ? AND bot_record_id = ? AND warehouse_id = ?", owner, w.BotRecordID, w.ID).Delete(&model.TgFileCopy{}).Error; err != nil {
			return errStorage
		}
		return mutationResult(tx.Delete(&w))
	})
}

func updateResourceCounts(tx *gorm.DB, r *model.TgResource) error {
	var stats struct {
		FileCount int
		TotalSize int64
	}
	if tx.Model(&model.TgResourceItem{}).Where("resource_id = ? AND owner_id = ? AND kind <> ?", r.ID, r.OwnerID, "text").Select("COUNT(*) AS file_count, COALESCE(SUM(file_size),0) AS total_size").Scan(&stats).Error != nil {
		return errStorage
	}
	r.FileCount, r.TotalSize = stats.FileCount, stats.TotalSize
	return nil
}

func (s *TgBotService) UpdateTgResource(ctx context.Context, owner uint, in request.UpdateTgResourceReq) error {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || tokenInText.MatchString(in.Title+" "+in.Description) {
		return errors.New("请检查资源标题和描述")
	}
	return fileTransaction(s.db.WithContext(ctx), func(tx *gorm.DB) error {
		var r model.TgResource
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("owner_id = ? AND id = ? AND status <> 'draft'", owner, in.ID).Take(&r).Error; err != nil {
			return fileResult(err)
		}
		if in.UpdatedAt != nil && !r.UpdatedAt.Equal(*in.UpdatedAt) {
			return errStale
		}
		if in.ItemIDs != nil {
			if in.UpdatedAt == nil || len(in.ItemIDs) == 0 {
				return errStale
			}
			var items []model.TgResourceItem
			if tx.Where("owner_id = ? AND resource_id = ?", owner, in.ID).Find(&items).Error != nil {
				return errStorage
			}
			remaining := make(map[uint]int, len(items))
			for _, i := range items {
				remaining[i.ID] = i.Position
			}
			for pos, id := range in.ItemIDs {
				old, ok := remaining[id]
				if !ok {
					return errStale
				}
				delete(remaining, id)
				if old != pos+1 && tx.Model(&model.TgResourceItem{}).Where("resource_id = ? AND id = ?", r.ID, id).Update("position", pos+1).Error != nil {
					return errStorage
				}
			}
			for id := range remaining {
				if tx.Where("resource_id = ? AND id = ?", r.ID, id).Delete(&model.TgResourceItem{}).Error != nil {
					return errStorage
				}
			}
			if err := updateResourceCounts(tx, &r); err != nil {
				return err
			}
		}
		r.Title, r.Description, r.Status = in.Title, in.Description, in.Status
		return mutationResult(tx.Model(&r).Where("owner_id = ? AND updated_at = ?", owner, r.UpdatedAt).Select("Title", "Description", "Status", "FileCount", "TotalSize", "UpdatedAt").Updates(&r))
	})
}

func deleteResourceIndex(tx *gorm.DB, owner, id uint) error {
	var resource model.TgResource
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("bot_record_id", "uploader_id", "status").Where("owner_id = ? AND id = ?", owner, id).Take(&resource).Error; err != nil {
		return fileResult(err)
	}
	if resource.Status == "draft" {
		// 只拦截接收器尚未处理完的转存。跳过并已推进轮询位置的记录可随草稿清理。
		var pending int64
		if err := tx.Table("telegram_file_copies p").Joins("JOIN telegram_file_configs c ON c.bot_record_id = p.bot_record_id AND c.owner_id = p.owner_id").
			Where("p.owner_id = ? AND p.resource_id = ? AND c.enabled = ?", owner, id, true).
			Where("c.queue_epoch < p.queue_epoch OR (c.queue_epoch = p.queue_epoch AND c.next_update <= p.update_id)").Count(&pending).Error; err != nil {
			return errStorage
		}
		if pending > 0 {
			return errors.New("私聊转存还未完成，请稍后再删除草稿")
		}
	}
	for _, table := range []any{&model.TgResourceItem{}, &model.TgShare{}, &model.TgFileDraft{}, &model.TgFileCopy{}, &model.TgPublishSelection{}} {
		if tx.Where("owner_id = ? AND resource_id = ?", owner, id).Delete(table).Error != nil {
			return errStorage
		}
	}
	if err := mutationResult(tx.Where("owner_id = ? AND id = ?", owner, id).Delete(&model.TgResource{})); err != nil || resource.UploaderID == "" {
		return err
	}
	remaining := tx.Model(&model.TgResource{}).Select("1").Where("owner_id = ? AND bot_record_id = ? AND uploader_id = ?", owner, resource.BotRecordID, resource.UploaderID)
	return fileResult(tx.Where("owner_id = ? AND bot_record_id = ? AND user_id = ?", owner, resource.BotRecordID, resource.UploaderID).Where("NOT EXISTS (?)", remaining).Delete(&model.TgFileUploader{}).Error)
}

func (s *TgBotService) DeleteTgResource(ctx context.Context, owner, id uint) error {
	return fileTransaction(s.db.WithContext(ctx), func(tx *gorm.DB) error {
		var count int64
		if tx.Model(&model.TgFileDraft{}).Where("owner_id = ? AND append_to = ?", owner, id).Count(&count).Error != nil {
			return errStorage
		}
		if count > 0 {
			return errors.New("有未完成的追加，请先完成或取消收录")
		}
		return deleteResourceIndex(tx, owner, id)
	})
}

func (s *TgBotService) CreateTgShare(ctx context.Context, owner uint, in request.TgShareReq) (res.TgShareInfo, error) {
	if in.ID != 0 {
		return res.TgShareInfo{}, errPolicy
	}
	return s.saveShare(ctx, owner, in)
}

func (s *TgBotService) UpdateTgShare(ctx context.Context, owner uint, in request.TgShareReq) (res.TgShareInfo, error) {
	if in.ID == 0 {
		return res.TgShareInfo{}, errMissing
	}
	return s.saveShare(ctx, owner, in)
}

func (s *TgBotService) saveShare(ctx context.Context, owner uint, in request.TgShareReq) (res.TgShareInfo, error) {
	var out res.TgShareInfo
	if in.Enabled && in.ExpiresAt != nil && !in.ExpiresAt.After(time.Now()) {
		return out, errors.New("到期时间需要晚于当前时间")
	}
	err := fileTransaction(s.db.WithContext(ctx), func(tx *gorm.DB) error {
		if err := validateRequiredChat(tx, owner, in.RequiredChatID); err != nil {
			return err
		}
		var resource model.TgResource
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("owner_id = ? AND id = ? AND status <> 'draft'", owner, in.ResourceID).Take(&resource).Error; err != nil {
			return fileResult(err)
		}
		var bot model.TgBot
		if err := tx.Select("id,username").Where("id = ? AND owner_id = ?", resource.BotRecordID, owner).Take(&bot).Error; err != nil {
			return fileResult(err)
		}
		share := model.TgShare{OwnerID: owner, BotRecordID: resource.BotRecordID, ResourceID: resource.ID}
		if in.ID != 0 {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("owner_id = ? AND id = ? AND resource_id = ?", owner, in.ID, resource.ID).Take(&share).Error; err != nil {
				return fileResult(err)
			}
		} else {
			share.Code = randomFileCode()
		}
		share.Mode, share.Enabled, share.Protect = in.Mode, in.Enabled, in.Protect
		share.MaxClaims, share.ExpiresAt, share.RequiredChatID = in.MaxClaims, in.ExpiresAt, in.RequiredChatID
		if share.MaxClaims > 0 && share.MaxClaims < share.Claims+share.Reserved {
			return errors.New("次数上限不能低于已领取和发送中的合计次数")
		}
		if tx.Save(&share).Error != nil {
			return errStorage
		}
		out = res.TgShareInfo{TgShare: share, ResourceTitle: resource.Title, URL: shareURL(bot.Username, share.Code)}
		return nil
	})
	return out, err
}

func (s *TgBotService) ResetTgShare(ctx context.Context, owner, id uint) (res.TgShareInfo, error) {
	var row res.TgShareInfo
	err := fileTransaction(s.db.WithContext(ctx), func(tx *gorm.DB) error {
		var share model.TgShare
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("owner_id = ? AND id = ?", owner, id).Take(&share).Error; err != nil {
			return fileResult(err)
		}
		// 核验资格期间尚未提交发送，也可立即释放。已标记待回执的批次由发送协程结算。
		stopped := tx.Model(&model.TgDelivery{}).
			Where("owner_id = ? AND bot_record_id = ? AND share_id = ? AND reserved = ?", owner, share.BotRecordID, id, true).
			Where("status IN ? AND pending_receipt = ?", []string{"partial", "queued", "sending"}, false).
			Updates(map[string]any{"reserved": false, "waiting": false, "last_error": shareResetReason,
				"status": gorm.Expr("CASE WHEN sent_count > 0 THEN 'partial' ELSE 'failed' END")})
		if stopped.Error != nil || stopped.RowsAffected > int64(share.Reserved) {
			return errStorage
		}
		if err := mutationResult(tx.Model(&share).Updates(map[string]any{"code": randomFileCode(), "reserved": gorm.Expr("reserved - ?", stopped.RowsAffected)})); err != nil {
			return err
		}
		return fileResult(shareQuery(tx, owner, request.TgFileSearch{}).Where("telegram_shares.id = ?", id).Select(shareFields).Take(&row).Error)
	})
	row.URL = shareURL(row.Username, row.Code)
	return row, err
}

func (s *TgBotService) DeleteTgShare(ctx context.Context, owner, id uint) error {
	return mutationResult(s.db.WithContext(ctx).Where("owner_id = ? AND id = ?", owner, id).Delete(&model.TgShare{}))
}
