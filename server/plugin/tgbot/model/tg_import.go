package model

import "time"

// 外部导入仅保存原件引用。临时转发的回执单独记录，清理后才能继续下一条。
type TgImportTask struct {
	ID               uint       `gorm:"primaryKey" json:"ID"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
	OwnerID          uint       `gorm:"not null;uniqueIndex:idx_import_request" json:"-"`
	BotRecordID      uint       `gorm:"not null;uniqueIndex:idx_import_request" json:"-"`
	WarehouseID      uint       `gorm:"not null;index" json:"warehouseId"`
	KeyID            uint       `gorm:"not null;uniqueIndex:idx_import_request" json:"-"`
	RequestID        string     `gorm:"size:80;not null;uniqueIndex:idx_import_request" json:"requestId"`
	Title            string     `gorm:"size:128" json:"title"`
	Status           string     `gorm:"size:16;index" json:"status"`
	ResourceID       uint       `json:"resourceId"`
	ShareID          uint       `json:"-"`
	LastError        string     `gorm:"size:256" json:"lastError"`
	Manifest         string     `gorm:"size:64" json:"-"`
	Lease            string     `gorm:"size:48" json:"-"`
	NextAt           *time.Time `json:"-"`
	ForwardAttempt   uint       `gorm:"not null;default:0" json:"-"`
	PendingSourceID  int64      `gorm:"not null;default:0" json:"-"` // 尚未拿到回执的原件，仅用于核对，不能用于删除
	PendingChatID    string     `gorm:"size:20" json:"-"`
	PendingMessageID int64      `gorm:"index" json:"-"`
	PendingUntil     *time.Time `json:"-"`
}

func (TgImportTask) TableName() string { return "telegram_import_tasks" }

// 已核验的媒体断点。成功入库后随事务删除，不暴露给资源列表或外部调用方。
type TgImportItem struct {
	OwnerID     uint   `gorm:"not null" json:"-"`
	BotRecordID uint   `gorm:"not null;index" json:"-"`
	TaskID      uint   `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Position    int    `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Media       string `gorm:"type:text;not null" json:"-"`
}

func (TgImportItem) TableName() string { return "telegram_import_items" }
