package model

import "time"

// TgImportTask makes an external message import idempotent without exposing
// Telegram file references to the caller. The source messages remain in the
// warehouse chat and the imported resource points at the copied Bot media.
type TgImportTask struct {
	ID          uint      `gorm:"primaryKey" json:"ID"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	OwnerID     uint      `gorm:"not null;index:idx_import_request" json:"-"`
	BotRecordID uint      `gorm:"not null;index:idx_import_request" json:"-"`
	WarehouseID uint      `gorm:"not null;index" json:"warehouseId"`
	KeyID       uint      `gorm:"not null;index:idx_import_request" json:"-"`
	RequestID   string    `gorm:"size:80;not null;uniqueIndex:idx_import_request" json:"requestId"`
	Title       string    `gorm:"size:128" json:"title"`
	Status      string    `gorm:"size:16;index" json:"status"`
	ResourceID  uint      `json:"resourceId"`
	ShareID     uint      `json:"-"`
	LastError   string    `gorm:"size:256" json:"lastError"`
}

func (TgImportTask) TableName() string { return "telegram_import_tasks" }
