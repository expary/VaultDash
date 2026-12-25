package model

import "time"

// 文件数据按本地 Bot 和账号隔离。原件留在 Telegram，删除索引时不向 Telegram 发送删除请求。
type TgFileConfig struct {
	ID                 uint              `gorm:"primaryKey" json:"ID"`
	CreatedAt          time.Time         `json:"createdAt"`
	UpdatedAt          time.Time         `json:"updatedAt"`
	OwnerID            uint              `gorm:"not null;index" json:"-"`
	BotRecordID        uint              `gorm:"not null;uniqueIndex" json:"botRecordId"`
	Enabled            bool              `gorm:"index" json:"enabled"`
	AdminIDs           []string          `gorm:"serializer:json;type:text" json:"adminIds"`
	AdminProfiles      []TgUploadProfile `gorm:"-" json:"adminProfiles"`
	DefaultWarehouseID uint              `json:"defaultWarehouseId"`
	AutoCollect        bool              `json:"autoCollect"`
	Mode               string            `gorm:"size:12" json:"mode"`
	Protect            bool              `json:"protect"`
	MaxClaims          int               `json:"maxClaims"`
	ExpireHours        int               `json:"expireHours"`
	RequiredChatID     string            `gorm:"size:20" json:"requiredChatId"`
	Status             string            `gorm:"size:16" json:"status"`
	CommandStatus      string            `gorm:"size:16" json:"commandStatus"`
	LastError          string            `gorm:"size:200" json:"lastError"`
	LastActiveAt       *time.Time        `json:"lastActiveAt"`
	Offset             int64             `gorm:"column:next_update" json:"-"`
	QueueEpoch         uint              `gorm:"not null;default:0" json:"-"`
	// 仅启用后占用真实 Bot ID，避免同一 Bot 被不同后台账号同时接管。
	ActiveBotID *string    `gorm:"size:20;uniqueIndex" json:"-"`
	Lease       string     `gorm:"size:48" json:"-"`
	LeaseUntil  *time.Time `json:"-"`
	StartedAt   *time.Time `json:"-"`
}

func (TgFileConfig) TableName() string { return "telegram_file_configs" }

// 仅保存待审核申请。审批后移除，已授权名单仍由 TgFileConfig 管理。
type TgUploadApplication struct {
	ID          uint      `gorm:"primaryKey" json:"ID"`
	CreatedAt   time.Time `json:"createdAt"`
	OwnerID     uint      `gorm:"not null;uniqueIndex:idx_upload_applicant" json:"-"`
	BotRecordID uint      `gorm:"not null;uniqueIndex:idx_upload_applicant" json:"botRecordId"`
	UserID      string    `gorm:"size:20;not null;uniqueIndex:idx_upload_applicant" json:"userId"`
	Name        string    `gorm:"size:256" json:"name"`
	Username    string    `gorm:"size:64" json:"username"`
	Avatar      []byte    `gorm:"->;-:migration" json:"avatar" swaggertype:"string" format:"byte"`
}

func (TgUploadApplication) TableName() string { return "telegram_upload_applications" }

// TgUploadProfile 只返回当前 Bot 的轻量资料，不包含头像的文件引用。
type TgUploadProfile struct {
	UserID   string `json:"userId"`
	Name     string `json:"name"`
	Username string `json:"username"`
	Avatar   []byte `json:"avatar" swaggertype:"string" format:"byte"`
}

// 只保存随机种子与当前窗口内的计数。加入码需结合服务端密钥才能得到。
type TgUploadInvite struct {
	BotRecordID uint           `gorm:"primaryKey;autoIncrement:false" json:"-"`
	OwnerID     uint           `gorm:"not null;index" json:"-"`
	Seed        []byte         `gorm:"not null" json:"-"`
	WindowStart *time.Time     `json:"-"`
	Failures    map[string]int `gorm:"serializer:json;type:text" json:"-"`
}

func (TgUploadInvite) TableName() string { return "telegram_upload_invites" }

type TgWarehouse struct {
	ID          uint      `gorm:"primaryKey" json:"ID"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	OwnerID     uint      `gorm:"not null;index" json:"-"`
	BotRecordID uint      `gorm:"not null;uniqueIndex:idx_warehouse_chat" json:"botRecordId"`
	Name        string    `gorm:"size:64" json:"name"`
	ChatID      string    `gorm:"size:20;not null;uniqueIndex:idx_warehouse_chat" json:"chatId"`
	Enabled     bool      `json:"enabled"`
	VerifiedAt  time.Time `json:"verifiedAt"`
}

func (TgWarehouse) TableName() string { return "telegram_warehouses" }

// TgFileUploader 按后台账号和 Bot 隔离上传者资料，同一人的多个合集共用缩略图。
type TgFileUploader struct {
	ID          uint       `gorm:"primaryKey" json:"-"`
	OwnerID     uint       `gorm:"not null;uniqueIndex:idx_file_uploader" json:"-"`
	BotRecordID uint       `gorm:"not null;uniqueIndex:idx_file_uploader" json:"-"`
	UserID      string     `gorm:"size:20;not null;uniqueIndex:idx_file_uploader" json:"-"`
	Name        string     `gorm:"size:256" json:"-"`
	Username    string     `gorm:"size:64" json:"-"`
	Avatar      []byte     `json:"-"`
	AvatarKey   string     `gorm:"size:256" json:"-"`
	NextSyncAt  *time.Time `json:"-"`
}

func (TgFileUploader) TableName() string { return "telegram_file_uploaders" }

type TgResource struct {
	ID          uint      `gorm:"primaryKey" json:"ID"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	OwnerID     uint      `gorm:"not null;index" json:"-"`
	BotRecordID uint      `gorm:"not null;index" json:"botRecordId"`
	WarehouseID uint      `gorm:"not null;index" json:"warehouseId"`
	UploaderID  string    `gorm:"size:20;index" json:"uploaderId"`
	Title       string    `gorm:"size:128" json:"title"`
	Description string    `gorm:"size:1000" json:"description"`
	Status      string    `gorm:"size:12;not null" json:"status"`
	FileCount   int       `json:"fileCount"`
	TotalSize   int64     `json:"totalSize"`
}

func (TgResource) TableName() string { return "telegram_resources" }

// 保留消息来源用于去重，仓库消息用于复制，文件引用和原始文本实体用于回退。
type TgResourceItem struct {
	ID              uint      `gorm:"primaryKey" json:"ID"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
	OwnerID         uint      `gorm:"not null;index" json:"-"`
	BotRecordID     uint      `gorm:"not null;uniqueIndex:idx_item_source" json:"-"`
	ResourceID      uint      `gorm:"not null;index:idx_item_position" json:"resourceId"`
	Position        int       `gorm:"index:idx_item_position" json:"position"`
	SourceChatID    string    `gorm:"size:20;not null;uniqueIndex:idx_item_source" json:"-"`
	SourceMessageID int64     `gorm:"not null;uniqueIndex:idx_item_source" json:"-"`
	ChatID          string    `gorm:"size:20" json:"-"`
	MessageID       int64     `json:"-"`
	MediaGroupID    string    `gorm:"size:80" json:"mediaGroupId"`
	Kind            string    `gorm:"size:20" json:"kind"`
	FileID          string    `gorm:"type:text" json:"-"`
	FileUniqueID    string    `gorm:"size:256" json:"-"`
	FileName        string    `gorm:"type:text" json:"fileName"`
	MimeType        string    `gorm:"size:255" json:"mimeType"`
	FileSize        int64     `json:"fileSize"`
	Text            string    `gorm:"column:message_text;type:text" json:"text"`
	Caption         string    `gorm:"type:text" json:"caption"`
	Entities        string    `gorm:"type:text" json:"-"`
	CaptionEntities string    `gorm:"type:text" json:"-"`
	MediaJSON       string    `gorm:"type:text" json:"-"`
}

func (TgResourceItem) TableName() string { return "telegram_resource_items" }

type TgShare struct {
	ID             uint       `gorm:"primaryKey" json:"ID"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	OwnerID        uint       `gorm:"not null;index" json:"-"`
	BotRecordID    uint       `gorm:"not null;index" json:"botRecordId"`
	ResourceID     uint       `gorm:"not null;index" json:"resourceId"`
	Code           string     `gorm:"size:48;not null;uniqueIndex" json:"code"`
	Enabled        bool       `json:"enabled"`
	Mode           string     `gorm:"size:12" json:"mode"`
	Protect        bool       `json:"protect"`
	RequiredChatID string     `gorm:"size:20" json:"requiredChatId"`
	ExpiresAt      *time.Time `json:"expiresAt"`
	MaxClaims      int        `json:"maxClaims"`
	Claims         int        `json:"claims"`
	Reserved       int        `json:"-"`
}

func (TgShare) TableName() string { return "telegram_shares" }

// TgFileDraft 使用单独的资源接收追加内容，确认后再原子合并到目标合集。
type TgFileDraft struct {
	DisplayedAt           *time.Time
	ID                    uint `gorm:"primaryKey"`
	CreatedAt             time.Time
	UpdatedAt             time.Time
	OwnerID               uint `gorm:"not null;index"`
	BotRecordID           uint `gorm:"not null;uniqueIndex:idx_file_session"`
	WarehouseID           uint `gorm:"not null;index"`
	ResourceID            uint `gorm:"not null;uniqueIndex"`
	AppendTo              uint
	AppendCode            string `gorm:"size:48" json:"-"`
	SourceChatID          string `gorm:"size:20;not null;uniqueIndex:idx_file_session"`
	UserID                string `gorm:"size:20;not null;uniqueIndex:idx_file_session"`
	Album                 string `gorm:"size:80;not null;uniqueIndex:idx_file_session"`
	NoticeID              int64
	PublishCategoryIDs    []uint `gorm:"serializer:json;type:text"`
	PublishCategoriesSet  bool   `gorm:"not null;default:false"`
	PublishMainPhotoCount int    `gorm:"not null;default:0"`
	PublishCaption        string `gorm:"type:text"`
	PublishTargetIDs      []uint `gorm:"serializer:json;type:text"`
	PublishTargetsSet     bool   `gorm:"not null;default:false"`
}

func (TgFileDraft) TableName() string { return "telegram_file_drafts" }

func FileModels() []any {
	return append([]any{
		&TgFileConfig{}, &TgUploadApplication{}, &TgUploadInvite{}, &TgWarehouse{}, &TgFileUploader{},
		&TgResource{}, &TgResourceItem{}, &TgFileDraft{}, &TgFileCopy{}, &TgShare{}, &TgDelivery{}, &TgDeliveryResume{},
		&TgUploadTask{}, &TgUploadFile{}, &TgUploadKey{}, &TgUploadCall{}, &TgImportTask{}, &TgImportItem{},
	}, publishModels()...)
}
