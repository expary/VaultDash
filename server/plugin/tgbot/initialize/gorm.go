package initialize

import (
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"gorm.io/gorm"
)

func Gorm(db *gorm.DB) error {
	return db.AutoMigrate(&model.TgBot{}, &model.TgBotGroup{})
}
