package initialize

import (
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/service"
	"gorm.io/gorm"
)

func Gorm(db *gorm.DB) error {
	if err := db.AutoMigrate(append([]any{&model.TgBot{}, &model.TgBotGroup{}}, model.FileModels()...)...); err != nil {
		return err
	}
	// 新的消息唯一索引就绪后，移除旧的每人每帖限制。原有领取码继续有效。
	if m := db.Migrator(); m.HasIndex(&model.TgCommentLink{}, "idx_comment_recipient") {
		if err := m.DropIndex(&model.TgCommentLink{}, "idx_comment_recipient"); err != nil {
			return err
		}
	}
	if err := service.BackfillFileUploaders(db); err != nil {
		return err
	}
	return service.BackfillUploadProfiles(db)
}
