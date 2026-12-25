package model

import "time"

// TgFileCopy 在私聊转存与目录提交之间保留来源和目标。MessageID 为零时
// 复制可能已经发生，不能自动重发。正数是可用于补写目录的仓库消息编号。
type TgFileCopy struct {
	ID              uint      `gorm:"primaryKey" json:"-"`
	CreatedAt       time.Time `json:"-"`
	OwnerID         uint      `gorm:"not null" json:"-"`
	BotRecordID     uint      `gorm:"not null;uniqueIndex:idx_file_copy_source" json:"-"`
	SourceChatID    string    `gorm:"size:20;not null;uniqueIndex:idx_file_copy_source" json:"-"`
	SourceMessageID int64     `gorm:"not null;uniqueIndex:idx_file_copy_source" json:"-"`
	QueueEpoch      uint      `gorm:"not null" json:"-"`
	UpdateID        int64     `gorm:"not null" json:"-"`
	WarehouseID     uint      `gorm:"not null" json:"-"`
	ChatID          string    `gorm:"size:20;not null" json:"-"`
	ResourceID      uint      `gorm:"not null;index" json:"-"`
	MessageID       int64     `gorm:"not null" json:"-"`
}

func (TgFileCopy) TableName() string { return "telegram_file_copies" }
