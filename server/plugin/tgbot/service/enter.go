package service

import (
	"net/http"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"gorm.io/gorm"
)

var ServiceGroupApp = new(ServiceGroup)

type ServiceGroup struct {
	TgBotService
}

type TgBotService struct {
	db      *gorm.DB
	key     *[32]byte
	client  *http.Client
	uploads *uploadStorage
	stats   *dashboardStats
}

func NewTgBotService(db *gorm.DB) (*TgBotService, error) {
	path, err := keyPath()
	if err != nil {
		return nil, err
	}
	var count int64
	if err = db.Model(&model.TgBot{}).Count(&count).Error; err != nil {
		return nil, err
	}
	key, err := loadKey(path, count == 0)
	if err != nil {
		return nil, err
	}
	return &TgBotService{db: db, key: key, uploads: newUploadStorage(path), stats: newDashboardStats(), client: &http.Client{
		Timeout: 6 * time.Second,
		// Telegram URLs contain the token. Never follow a redirect.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}
