package response

import (
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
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
	WarehouseChatID string               `json:"-"`
	Group           *model.TgChatProfile `json:"group" gorm:"-"`
	WarehouseName   string               `json:"warehouseName"`
}
type TgBotEndpoint struct {
	LocalAddress string `json:"localAddress"`
	LocalReady   bool   `json:"localReady"`
	MaxFileSize  int64  `json:"maxFileSize"`
}

type TgImportInfo struct {
	ResourceID uint   `json:"resourceId"`
	Title      string `json:"title"`
	FileCount  int    `json:"fileCount"`
	TotalSize  int64  `json:"totalSize"`
	ShareURL   string `json:"shareUrl"`
}
