package service

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	res "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 申请人仅取自私聊发送者，带加入码的消息由独立流程处理。
func (s *TgBotService) applyForFileUpload(ctx context.Context, bot model.TgBot, from fileUser) error {
	user := strconv.FormatInt(from.ID, 10)
	if !validTelegramNumber(user) || from.IsBot {
		return nil
	}
	return fileTransaction(s.db.WithContext(ctx), func(tx *gorm.DB) error {
		var cfg model.TgFileConfig
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("owner_id = ? AND bot_record_id = ? AND enabled = ?", bot.OwnerID, bot.ID, true).Take(&cfg).Error; e != nil {
			return fileResult(e)
		}
		if slices.Contains(cfg.AdminIDs, user) {
			return nil
		}
		name, username := uploaderNames(from)
		application := model.TgUploadApplication{OwnerID: bot.OwnerID, BotRecordID: bot.ID, UserID: user, Name: name, Username: username}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&application).Error; err != nil {
			return errStorage
		}
		return fileResult(saveFileUploader(tx, bot.OwnerID, bot.ID, from))
	})
}

func (s *TgBotService) GetTgUploadApplicationList(ctx context.Context, owner uint, q request.TgFileSearch) ([]model.TgUploadApplication, int64, error) {
	if q.BotRecordID == 0 {
		return nil, 0, errMissing
	}
	if _, err := s.findBot(ctx, owner, q.BotRecordID); err != nil {
		return nil, 0, err
	}
	db := fileQuery(s.db.WithContext(ctx), "telegram_upload_applications", owner, q, "user_id", "name", "username")
	const fields = `telegram_upload_applications.*, (SELECT p.avatar FROM telegram_file_uploaders p
WHERE p.owner_id = telegram_upload_applications.owner_id AND p.bot_record_id = telegram_upload_applications.bot_record_id
 AND p.user_id = telegram_upload_applications.user_id) AS avatar`
	return filePage[model.TgUploadApplication](db, fields, "id ASC", q)
}

// 审批与名单写入原子提交。仅在允许后发送一次通知，失败不回滚已生效的决定。
func (s *TgBotService) ReviewTgUploadApplication(ctx context.Context, owner uint, in request.ReviewTgUploadApplicationReq) (res.TgUploadReview, error) {
	var result res.TgUploadReview
	if in.Decision != "allow" && in.Decision != "reject" {
		return result, errors.New("请选择允许或拒绝")
	}
	bot, err := s.findBot(ctx, owner, in.BotRecordID)
	if err != nil {
		return result, err
	}
	var application model.TgUploadApplication
	err = fileTransaction(s.db.WithContext(ctx), func(tx *gorm.DB) error {
		var cfg model.TgFileConfig
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("owner_id = ? AND bot_record_id = ?", owner, bot.ID).Take(&cfg).Error; e != nil {
			return fileResult(e)
		}
		lookup := tx.Where("id = ? AND owner_id = ? AND bot_record_id = ?", in.ID, owner, bot.ID).Limit(1).Find(&application)
		if lookup.Error != nil {
			return errStorage
		}
		if lookup.RowsAffected == 0 || !validTelegramNumber(application.UserID) {
			return errors.New("申请已处理或不存在，请刷新列表")
		}
		if in.Decision == "allow" {
			if err := addUploadAdmin(tx, &cfg, application.UserID); err != nil {
				return err
			}
		}
		result.AdminIDs = cfg.AdminIDs
		if err := mutationResult(tx.Where("owner_id = ? AND bot_record_id = ?", owner, bot.ID).Delete(&application)); err != nil {
			return err
		}
		if in.Decision == "reject" && !slices.Contains(cfg.AdminIDs, application.UserID) {
			return removeUnusedUploadProfile(tx, owner, bot.ID, application.UserID)
		}
		return nil
	})
	if err != nil {
		return res.TgUploadReview{}, err
	}
	if in.Decision == "allow" {
		id, raw, err := s.openToken(bot.SealedToken)
		defer clear(raw)
		if err == nil && id == bot.BotID {
			result.Notified = s.fileNotice(ctx, string(raw), application.UserID, 0, "通过", nil) != 0
		}
	}
	return result, nil
}
