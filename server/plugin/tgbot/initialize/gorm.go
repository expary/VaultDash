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
	// 历史任务和接收器都从第 0 代开始。先建立新唯一索引，再移除旧约束。
	if m := db.Migrator(); m.HasIndex(&model.TgDelivery{}, "idx_delivery_update") {
		if err := m.DropIndex(&model.TgDelivery{}, "idx_delivery_update"); err != nil {
			return err
		}
	}
	// 只为仍在预留且能从历史入口核实本人的任务补齐帖子归属。已清理的入口不推测来源。
	post := db.Model(&model.TgCommentLink{}).Select("task_id").
		Where("owner_id = telegram_deliveries.owner_id AND bot_record_id = telegram_deliveries.bot_record_id").
		Where("user_id = telegram_deliveries.user_id AND code = telegram_deliveries.entry_code")
	if err := db.Model(&model.TgDelivery{}).Where("reserved = ? AND entry_code <> '' AND (comment_task_id IS NULL OR comment_task_id = 0)", true).
		Where("EXISTS (?)", post).UpdateColumn("comment_task_id", post).Error; err != nil {
		return err
	}
	if err := service.BackfillFileUploaders(db); err != nil {
		return err
	}
	return service.BackfillUploadProfiles(db)
}
