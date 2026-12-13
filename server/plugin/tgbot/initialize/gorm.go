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
	if err := service.BackfillFileUploaders(db); err != nil {
		return err
	}
	return service.BackfillUploadProfiles(db)
}
