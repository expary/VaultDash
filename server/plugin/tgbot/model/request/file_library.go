package request

import "time"

type TgFileSearch struct {
	TgBotSearch
	KeyID          uint       `form:"keyId" json:"keyId"`
	BotRecordID    uint       `form:"botRecordId" json:"botRecordId"`
	WarehouseID    uint       `form:"warehouseId" json:"warehouseId"`
	ResourceID     uint       `form:"resourceId" json:"resourceId"`
	Status         string     `form:"status" json:"status" binding:"max=16"`
	Kind           string     `form:"kind" json:"kind" binding:"max=20"`
	StartCreatedAt *time.Time `form:"startCreatedAt" json:"startCreatedAt"`
	EndCreatedAt   *time.Time `form:"endCreatedAt" json:"endCreatedAt"`
}

type TgFileConfigReq struct {
	BotRecordID        uint     `form:"botRecordId" json:"botRecordId" binding:"required"`
	Enabled            bool     `json:"enabled"`
	SyncCommands       bool     `json:"syncCommands"`
	AdminIDs           []string `json:"adminIds" binding:"max=100,dive,max=20"`
	PreviousAdminIDs   []string `json:"previousAdminIds" binding:"max=100,dive,max=20"`
	DefaultWarehouseID uint     `json:"defaultWarehouseId"`
	AutoCollect        bool     `json:"autoCollect"`
	Mode               string   `json:"mode" binding:"required,oneof=all page catalog"`
	Protect            bool     `json:"protect"`
	MaxClaims          int      `json:"maxClaims" binding:"min=0,max=1000000"`
	ExpireHours        int      `json:"expireHours" binding:"min=0,max=87600"`
	RequiredChatID     string   `json:"requiredChatId" binding:"max=20"`
}

type TgUploadInviteReq struct {
	BotRecordID uint `form:"botRecordId" json:"botRecordId" binding:"required"`
}

type RemoveTgUploadAdminReq struct {
	BotRecordID uint   `form:"botRecordId" json:"botRecordId" binding:"required"`
	UserID      string `form:"userId" json:"userId" binding:"required,max=20"`
}

type ReviewTgUploadApplicationReq struct {
	ID          uint   `json:"id" binding:"required"`
	BotRecordID uint   `json:"botRecordId" binding:"required"`
	Decision    string `json:"decision" binding:"required,oneof=allow reject"`
}

type TgWarehouseReq struct {
	ID          uint   `json:"id"`
	BotRecordID uint   `json:"botRecordId" binding:"required"`
	ChatID      string `json:"chatId" binding:"required,max=20"`
	Name        string `json:"name" binding:"required,max=64"`
	Enabled     bool   `json:"enabled"`
}

type UpdateTgResourceReq struct {
	ID          uint       `json:"id" binding:"required"`
	Title       string     `json:"title" binding:"required,max=128"`
	Description string     `json:"description" binding:"max=1000"`
	Status      string     `json:"status" binding:"required,oneof=ready paused"`
	UpdatedAt   *time.Time `json:"updatedAt"`
	ItemIDs     []uint     `json:"itemIds" binding:"omitempty,min=1,dive,gt=0"`
}

type TgShareReq struct {
	ID             uint       `json:"id"`
	ResourceID     uint       `json:"resourceId" binding:"required"`
	Mode           string     `json:"mode" binding:"required,oneof=all page catalog"`
	Enabled        bool       `json:"enabled"`
	Protect        bool       `json:"protect"`
	RequiredChatID string     `json:"requiredChatId" binding:"max=20"`
	ExpiresAt      *time.Time `json:"expiresAt"`
	MaxClaims      int        `json:"maxClaims" binding:"min=0,max=1000000"`
}
