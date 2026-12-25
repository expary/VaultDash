package model

import "time"

// TgChannelPost 只保留频道帖子编号、相册标识和最近的 Telegram 计数，不保存帖子内容。
type TgChannelPost struct {
	OwnerID     uint       `gorm:"not null;index" json:"-"`
	BotRecordID uint       `gorm:"primaryKey;autoIncrement:false" json:"-"`
	ChatID      string     `gorm:"primaryKey;size:20" json:"-"`
	PostID      int64      `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Album       string     `gorm:"size:80" json:"-"`
	PostedAt    time.Time  `gorm:"not null" json:"-"`
	SyncedAt    *time.Time `json:"-"`
	Views       *int64     `json:"-"`
	Forwards    *int64     `json:"-"`
	Comments    *int64     `json:"-"`
	Reactions   *int64     `json:"-"`
}

func (TgChannelPost) TableName() string { return "telegram_channel_posts" }
