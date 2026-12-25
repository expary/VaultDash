package model

import "time"

// TgBotGroup stores the last verified membership of one locally saved bot.
type TgBotGroup struct {
	BotRecordID  uint            `gorm:"primaryKey;autoIncrement:false" json:"-"`
	ChatID       string          `gorm:"primaryKey;size:20" json:"chatId"`
	Title        string          `gorm:"size:256;not null" json:"title"`
	Username     string          `gorm:"size:64" json:"username"`
	Visibility   string          `gorm:"size:12" json:"visibility"`
	MemberCount  *int            `json:"memberCount"`
	CountCurrent bool            `json:"countCurrent"`
	CountAt      *time.Time      `json:"-"` // 最近一次成功读取人数，不影响身份核验时间。
	Avatar       []byte          `json:"avatar" swaggertype:"string" format:"byte"`
	AvatarStatus string          `gorm:"size:16" json:"avatarStatus"`
	AvatarKey    string          `gorm:"size:256" json:"-"`
	Type         string          `gorm:"size:16;not null" json:"type"`
	Role         string          `gorm:"size:16;not null" json:"role"`
	Permissions  map[string]bool `gorm:"serializer:json;type:text" json:"permissions"`
	Anonymous    *bool           `json:"anonymous"`
	VerifiedAt   time.Time       `json:"verifiedAt"`
}

func (TgBotGroup) TableName() string { return "telegram_bot_groups" }

// TgChatProfile 是已有群聊记录的展示字段，不包含成员、权限和 Telegram 文件引用。
type TgChatProfile struct {
	BotRecordID  uint   `json:"-"`
	ChatID       string `json:"chatId"`
	Title        string `json:"title"`
	Type         string `json:"type"`
	Avatar       []byte `json:"avatar" swaggertype:"string" format:"byte"`
	AvatarStatus string `json:"avatarStatus"`
}
