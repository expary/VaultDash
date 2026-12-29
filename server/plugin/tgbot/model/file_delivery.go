package model

import "time"

// TgDelivery 是一次领取的持久化任务和发放记录。只存资源项主键，不复制聊天内容。
// SentCount 包含文字，SentFiles 只统计 Telegram 已确认发出的文件。
type TgDelivery struct {
	ID          uint      `gorm:"primaryKey" json:"ID"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	OwnerID     uint      `gorm:"not null;index" json:"-"`
	BotRecordID uint      `gorm:"not null;uniqueIndex:idx_delivery_queue_update;index:idx_delivery_due" json:"botRecordId"`
	ResourceID  uint      `gorm:"not null;index" json:"resourceId"`
	ShareID     uint      `gorm:"not null;index:idx_delivery_recipient" json:"shareId"`
	UserID      string    `gorm:"size:20;not null;index:idx_delivery_recipient" json:"userId"`
	Mode        string    `gorm:"size:12;not null" json:"mode"`
	Status      string    `gorm:"size:16;not null;index:idx_delivery_due" json:"status"`
	SentCount   int       `json:"sentCount"`
	TotalCount  int       `json:"totalCount"`
	SentFiles   int       `json:"sentFiles"`
	TotalFiles  int       `json:"totalFiles"`
	LastError   string    `gorm:"size:200" json:"lastError"`
	// 清理列表时保留发放凭据，避免旧记录重新出现或影响领取配额与去重。
	HiddenAt *time.Time `json:"-"`

	// LinkCode 用于使重置前的旧任务失效。NextAt 也是发送中的租约到期时间。
	EntryCode      string    `gorm:"size:64" json:"-"` // 继续领取按钮沿用评论人的入口，避免公开原分享码。
	CommentTaskID  uint      `json:"-"`                // 专属入口过期后仍可识别原帖和预留任务。
	LinkCode       string    `gorm:"size:64;not null" json:"-"`
	QueueEpoch     uint      `gorm:"not null;default:0;uniqueIndex:idx_delivery_queue_update" json:"-"`
	UpdateID       int64     `gorm:"not null;uniqueIndex:idx_delivery_queue_update" json:"-"`
	ItemIDs        []uint    `gorm:"serializer:json" json:"-"`
	NoticeID       int64     `json:"-"`
	Reserved       bool      `gorm:"not null" json:"-"`
	PendingReceipt bool      `json:"-"`
	Waiting        bool      `json:"waiting"`
	PageStart      int       `json:"-"`
	Attempts       int       `json:"-"`
	NextAt         time.Time `gorm:"index:idx_delivery_due" json:"-"`
}

func (TgDelivery) TableName() string { return "telegram_deliveries" }

// 首次领取的更新编号保留在 TgDelivery。每次续领单独记录，避免重放时再次推进或新建任务。
type TgDeliveryResume struct {
	BotRecordID uint  `gorm:"primaryKey;autoIncrement:false" json:"-"`
	QueueEpoch  uint  `gorm:"primaryKey;autoIncrement:false" json:"-"`
	UpdateID    int64 `gorm:"primaryKey;autoIncrement:false" json:"-"`
	OwnerID     uint  `gorm:"not null" json:"-"`
	DeliveryID  uint  `gorm:"not null" json:"-"`
}

func (TgDeliveryResume) TableName() string { return "telegram_delivery_resumes" }
