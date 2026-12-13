package response

import (
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"time"
)

type TgUploadInfo struct {
	model.TgUploadTask
	WarehouseName string               `json:"warehouseName"`
	ShareIDCode   string               `gorm:"column:share_code" json:"shareId"`
	ShareURL      string               `gorm:"-" json:"shareUrl"`
	Username      string               `json:"-"`
	Files         []model.TgUploadFile `gorm:"-" json:"files"`
}
type TgUploadKeyInfo struct {
	model.TgUploadKey
	WarehouseName string `json:"warehouseName"`
}
type TgBotEndpoint struct {
	Mode            string     `json:"mode"`
	SwitchTo        string     `json:"switchTo"`
	LocalAddress    string     `json:"localAddress"`
	LocalReady      bool       `json:"localReady"`
	CloudAfter      *time.Time `json:"cloudAfter"`
	MaxFileSize     int64      `json:"maxFileSize"`
	ReceiverEnabled bool       `json:"receiverEnabled"`
}
