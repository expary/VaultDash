package model

import "time"

// 文件任务与 Telegram 发放任务独立。发放只读取已确认入库的完整合集。
type TgUploadTask struct {
	MainPhotoCount     int        `gorm:"not null;default:0" json:"-"`
	PublishCaption     string     `gorm:"type:text" json:"-"`
	PublishTargetIDs   []uint     `gorm:"serializer:json;type:text" json:"-"`
	ScheduledAt        *time.Time `json:"scheduledAt"`
	PublishCategoryIDs []uint     `gorm:"serializer:json;type:text" json:"-"`
	AutoPublish        bool       `json:"autoPublish"`
	ID                 uint       `gorm:"primaryKey" json:"ID"`
	CreatedAt          time.Time  `json:"createdAt"`
	UpdatedAt          time.Time  `json:"updatedAt"`
	OwnerID            uint       `gorm:"not null;uniqueIndex:idx_upload_request" json:"-"`
	BotRecordID        uint       `gorm:"not null;index" json:"botRecordId"`
	WarehouseID        uint       `gorm:"not null;index" json:"warehouseId"`
	KeyID              uint       `gorm:"not null;uniqueIndex:idx_upload_request" json:"keyId"`
	RequestID          string     `gorm:"size:80;not null;uniqueIndex:idx_upload_request" json:"requestId"`
	Manifest           string     `gorm:"size:64" json:"-"`
	Title              string     `gorm:"size:128" json:"title"`
	Source             string     `gorm:"size:12" json:"source"`
	AutoShare          bool       `json:"autoShare"`
	Status             string     `gorm:"size:16;index" json:"status"`
	LastError          string     `gorm:"size:256" json:"lastError"`
	FileCount          int        `json:"fileCount"`
	SentFiles          int        `json:"sentFiles"`
	TotalSize          int64      `json:"totalSize"`
	Received           int64      `json:"received"`
	ResourceID         uint       `json:"resourceId"`
	ShareID            uint       `json:"-"`
	PendingReceipt     bool       `json:"-"`
	Lease              string     `gorm:"size:48" json:"-"`
	NextAt             time.Time  `gorm:"index" json:"-"`
}

func (TgUploadTask) TableName() string { return "telegram_upload_tasks" }

type TgUploadFile struct {
	ID              uint   `gorm:"primaryKey" json:"-"`
	OwnerID         uint   `gorm:"not null;index" json:"-"`
	BotRecordID     uint   `gorm:"not null;index" json:"-"`
	TaskID          uint   `gorm:"uniqueIndex:idx_upload_position" json:"-"`
	Position        int    `gorm:"uniqueIndex:idx_upload_position" json:"position"`
	FileName        string `gorm:"size:255" json:"fileName"`
	FileSize        int64  `json:"fileSize"`
	SHA256          string `gorm:"size:64" json:"sha256"`
	Received        int64  `json:"received"`
	Path            string `gorm:"type:text" json:"-"`
	MessageID       int64  `json:"-"`
	FileID          string `gorm:"type:text" json:"-"`
	FileUniqueID    string `gorm:"size:256" json:"-"`
	MimeType        string `gorm:"size:255" json:"-"`
}

func (TgUploadFile) TableName() string { return "telegram_upload_files" }

// 只持久化高熵调用密钥的摘要，不能由后台回显密钥。
type TgUploadKey struct {
	ID          uint       `gorm:"primaryKey" json:"ID"`
	OwnerID     uint       `gorm:"not null;index" json:"-"`
	BotRecordID uint       `gorm:"not null;index" json:"botRecordId"`
	WarehouseID uint       `gorm:"not null;index" json:"warehouseId"`
	CreatedAt   time.Time  `json:"createdAt"`
	Name        string     `gorm:"size:64" json:"name"`
	Digest      string     `gorm:"size:64;uniqueIndex;not null" json:"-"`
	AllowedIPs  []string   `gorm:"serializer:json;type:text" json:"allowedIps"`
	RevokedAt   *time.Time `json:"revokedAt"`
	LastUsedAt  *time.Time `json:"lastUsedAt"`
}

func (TgUploadKey) TableName() string { return "telegram_upload_keys" }

type TgUploadCall struct {
	ID          uint      `gorm:"primaryKey" json:"ID"`
	OwnerID     uint      `gorm:"not null;index" json:"-"`
	BotRecordID uint      `gorm:"not null;index" json:"botRecordId"`
	KeyID       uint      `gorm:"index" json:"keyId"`
	CreatedAt   time.Time `json:"createdAt"`
	Address     string    `gorm:"size:48" json:"address"`
	Action      string    `gorm:"size:48" json:"action"`
	Success     bool      `json:"success"`
}

func (TgUploadCall) TableName() string { return "telegram_upload_calls" }
