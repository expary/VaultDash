package service

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func uploaderNames(from fileUser) (name, username string) {
	name = fileShort(from.FirstName+" "+from.LastName, 256)
	if tokenInText.MatchString(name) {
		name = ""
	}
	if validUsername.MatchString(from.Username) {
		username = from.Username
	}
	return
}

func saveFileUploader(tx *gorm.DB, owner, bot uint, from fileUser) error {
	name, username := uploaderNames(from)
	profile := model.TgFileUploader{OwnerID: owner, BotRecordID: bot, UserID: strconv.FormatInt(from.ID, 10), Name: name, Username: username}
	conflict := clause.OnConflict{Columns: []clause.Column{{Name: "owner_id"}, {Name: "bot_record_id"}, {Name: "user_id"}}}
	if name == "" {
		conflict.DoNothing = true
	} else {
		conflict.DoUpdates = clause.AssignmentColumns([]string{"name", "username"})
	}
	return tx.Clauses(conflict).Create(&profile).Error
}

// BackfillFileUploaders 仅从草稿或唯一的私聊来源恢复上传者。空字符串标记无法确定的历史记录。
func BackfillFileUploaders(db *gorm.DB) error {
	for {
		var rows []struct {
			ID, OwnerID, BotRecordID        uint
			DraftUser, MinSource, MaxSource string
		}
		err := db.Table("telegram_resources r").
			Select("r.id, r.owner_id, r.bot_record_id, d.user_id AS draft_user, MIN(i.source_chat_id) AS min_source, MAX(i.source_chat_id) AS max_source").
			Joins("LEFT JOIN telegram_file_drafts d ON d.resource_id = r.id AND d.owner_id = r.owner_id AND d.bot_record_id = r.bot_record_id").
			Joins("LEFT JOIN telegram_resource_items i ON i.resource_id = r.id AND i.owner_id = r.owner_id AND i.bot_record_id = r.bot_record_id").
			Where("r.uploader_id IS NULL").Group("r.id, r.owner_id, r.bot_record_id, d.user_id").Order("r.id").Limit(200).Scan(&rows).Error
		if err != nil || len(rows) == 0 {
			return err
		}
		if err := db.Transaction(func(tx *gorm.DB) error {
			for _, row := range rows {
				user := row.DraftUser
				if user == "" && row.MinSource == row.MaxSource {
					user = row.MinSource
				}
				if !validTelegramNumber(user) {
					user = ""
				}
				result := tx.Model(&model.TgResource{}).Where("id = ? AND owner_id = ? AND bot_record_id = ? AND uploader_id IS NULL", row.ID, row.OwnerID, row.BotRecordID).UpdateColumn("uploader_id", user)
				if result.Error != nil {
					return result.Error
				}
				if user != "" && result.RowsAffected == 1 {
					id, _ := strconv.ParseInt(user, 10, 64)
					if err := saveFileUploader(tx, row.OwnerID, row.BotRecordID, fileUser{ID: id}); err != nil {
						return err
					}
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
}

// 跟随文件接收器的生命周期异步刷新，收录、发放和后台查询均不等待头像下载。
func (s *TgBotService) runFileUploaders(ctx context.Context, bot model.TgBot, token string) {
	for ctx.Err() == nil {
		var profile model.TgFileUploader
		result := s.db.WithContext(ctx).Where("owner_id = ? AND bot_record_id = ?", bot.OwnerID, bot.ID).
			Where("next_sync_at IS NULL OR next_sync_at <= ?", time.Now().UTC()).Order("id").Limit(1).Find(&profile)
		if result.Error == nil && result.RowsAffected == 1 {
			s.syncFileUploader(ctx, token, profile)
		}
		if !waitFile(ctx, 3*time.Second) {
			return
		}
	}
}

func (s *TgBotService) syncFileUploader(parent context.Context, token string, profile model.TgFileUploader) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	id, err := strconv.ParseInt(profile.UserID, 10, 64)
	if err != nil || id <= 0 {
		return
	}
	changes := map[string]any{}
	retry := false
	if profile.Name == "" {
		chat, code := telegramCall[struct {
			fileUser
			Type string `json:"type"`
		}](ctx, s.client, token, "getChat", map[string]int64{"chat_id": id})
		if code == http.StatusOK && chat.ID == id && chat.Type == "private" && !chat.IsBot {
			name, username := uploaderNames(chat.fileUser)
			// 同步期间收到的新消息带有更新的用户资料，优先保留。
			changes["name"] = gorm.Expr("CASE WHEN name = '' THEN ? ELSE name END", name)
			changes["username"] = gorm.Expr("CASE WHEN username = '' THEN ? ELSE username END", username)
		} else {
			retry = code >= 500 || code == 0 || code == http.StatusTooManyRequests
		}
	}
	photo := model.TgBotHealth{Avatar: profile.Avatar, AvatarKey: profile.AvatarKey}
	s.syncAvatar(ctx, token, id, &photo)
	interval := 24 * time.Hour
	if photo.AvatarStatus == "unknown" || retry {
		interval = 5 * time.Minute
	}
	if photo.AvatarStatus != "unknown" && (photo.AvatarKey != profile.AvatarKey || len(photo.Avatar) != len(profile.Avatar)) {
		changes["avatar"], changes["avatar_key"] = photo.Avatar, photo.AvatarKey
	}
	changes["next_sync_at"] = time.Now().UTC().Add(interval)
	s.db.WithContext(parent).Model(&profile).Where("owner_id = ? AND bot_record_id = ? AND user_id = ?", profile.OwnerID, profile.BotRecordID, profile.UserID).UpdateColumns(changes)
}

// 只补齐旧管理员和待审用户缺失的档案，图片仍由接收器异步下载。
func BackfillUploadProfiles(db *gorm.DB) error {
	var configs []model.TgFileConfig
	err := db.FindInBatches(&configs, 100, func(tx *gorm.DB, _ int) error {
		for _, cfg := range configs {
			if err := ensureUploadProfiles(tx, cfg); err != nil {
				return err
			}
		}
		return nil
	}).Error
	if err != nil {
		return err
	}
	var rows []model.TgUploadApplication
	return db.FindInBatches(&rows, 100, func(tx *gorm.DB, _ int) error {
		profiles := make([]model.TgFileUploader, 0, len(rows))
		for _, r := range rows {
			profiles = append(profiles, model.TgFileUploader{OwnerID: r.OwnerID, BotRecordID: r.BotRecordID, UserID: r.UserID, Name: r.Name, Username: r.Username})
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&profiles).Error
	}).Error
}

func ensureUploadProfiles(tx *gorm.DB, cfg model.TgFileConfig) error {
	profiles := make([]model.TgFileUploader, 0, len(cfg.AdminIDs))
	for _, id := range cfg.AdminIDs {
		if validTelegramNumber(id) {
			profiles = append(profiles, model.TgFileUploader{OwnerID: cfg.OwnerID, BotRecordID: cfg.BotRecordID, UserID: id})
		}
	}
	if len(profiles) == 0 {
		return nil
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&profiles).Error
}

func removeUnusedUploadProfile(tx *gorm.DB, owner, bot uint, user string) error {
	const match = "owner_id = ? AND bot_record_id = ? AND user_id = ?"
	resources := tx.Model(&model.TgResource{}).Select("1").Where("owner_id = ? AND bot_record_id = ? AND uploader_id = ?", owner, bot, user)
	pending := tx.Model(&model.TgUploadApplication{}).Select("1").Where(match, owner, bot, user)
	return fileResult(tx.Where(match, owner, bot, user).Where("NOT EXISTS (?) AND NOT EXISTS (?)", resources, pending).Delete(&model.TgFileUploader{}).Error)
}

func loadAdminProfiles(db *gorm.DB, cfg *model.TgFileConfig) error {
	cfg.AdminProfiles = []model.TgUploadProfile{}
	if len(cfg.AdminIDs) == 0 {
		return nil
	}
	return fileResult(db.Model(&model.TgFileUploader{}).Select("user_id, name, username, avatar").Where("owner_id = ? AND bot_record_id = ? AND user_id IN ?", cfg.OwnerID, cfg.BotRecordID, cfg.AdminIDs).Scan(&cfg.AdminProfiles).Error)
}
