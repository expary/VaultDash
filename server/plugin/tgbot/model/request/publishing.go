package request

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
)

type TgPublishCategoryReq struct {
	ID          uint   `json:"id"`
	BotRecordID uint   `json:"botRecordId" binding:"required"`
	Name        string `json:"name" binding:"required,max=32"`
}
type TgPublishTargetReq struct {
	ID          uint   `json:"id"`
	BotRecordID uint   `json:"botRecordId" binding:"required"`
	ChatID      string `json:"chatId" binding:"required,max=20"`
	Enabled     bool   `json:"enabled"`
}
type TgPublishTemplateReq struct {
	CommentKeyword  string `json:"commentKeyword" binding:"max=32"`
	ID              uint   `json:"id"`
	BotRecordID     uint   `json:"botRecordId" binding:"required"`
	Name            string `json:"name" binding:"required,max=64"`
	Body            string `json:"body" binding:"required,max=1024"`
	Mode            string `json:"mode" binding:"required,oneof=media video link comment"`
	PhotoCount      int    `json:"photoCount" binding:"min=1,max=10"`
	VideoLimit      int    `json:"videoLimit" binding:"min=0,max=1000"`
	Protect         bool   `json:"protect"`
	IntervalSeconds int    `json:"intervalSeconds" binding:"min=1,max=3600"`
}
type TgPublishRuleReq struct {
	ID            uint                  `json:"id"`
	BotRecordID   uint                  `json:"botRecordId" binding:"required"`
	TargetID      uint                  `json:"targetId" binding:"required"`
	TemplateID    uint                  `json:"templateId" binding:"required"`
	CategoryIDs   []uint                `json:"categoryIds" binding:"max=100,dive,gt=0"`
	AllCategories bool                  `json:"allCategories"`
	Enabled       bool                  `json:"enabled"`
	Automatic     bool                  `json:"automatic"`
	Schedule      []model.TgPublishSlot `json:"schedule" binding:"max=24"`
}
type TgPublishContent struct {
	CommentKeyword string `json:"commentKeyword" binding:"max=32"`
	Direct         bool   `json:"direct"`
	Caption        string `json:"caption" binding:"max=1024"`
	ReplyPhotoIDs  []uint `json:"replyPhotoIds" binding:"max=1000,dive,gt=0"`
	TargetIDs      []uint `json:"targetIds" binding:"max=100,dive,gt=0"`
	Title          string `json:"title" binding:"required,max=128"`
	Description    string `json:"description" binding:"max=1000"`
	CategoryIDs    []uint `json:"categoryIds" binding:"max=100,dive,gt=0"`
	PhotoIDs       []uint `json:"photoIds" binding:"max=10,dive,gt=0"`
	VideoIDs       []uint `json:"videoIds" binding:"max=1000,dive,gt=0"`
}
type TgPublishPreviewReq struct {
	ResourceID uint              `json:"resourceId" binding:"required"`
	Content    *TgPublishContent `json:"content"`
}
type TgPublishSaveReq struct {
	ResourceID uint              `json:"resourceId" binding:"required"`
	Content    *TgPublishContent `json:"content" binding:"required"`
	Version    string            `json:"version" binding:"required,len=64,hexadecimal"`
}
type TgPublishSubmitReq struct {
	TgPublishSaveReq
	TargetIDs   []uint     `json:"targetIds" binding:"required,min=1,max=100,dive,gt=0"`
	ScheduledAt *time.Time `json:"scheduledAt"`
}
type TgPublishAction struct {
	ID        uint   `json:"id" binding:"required"`
	Version   uint   `json:"version" binding:"required,min=1"`
	Action    string `json:"action" binding:"required,oneof=retry cancel confirm resend"`
	MessageID int64  `json:"messageId" binding:"min=0"`
}
