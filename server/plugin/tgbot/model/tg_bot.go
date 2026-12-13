package model

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// TgBotHealth holds the latest check and the last confirmed Telegram profile.
type TgBotHealth struct {
	Status                string     `gorm:"size:16;not null;default:unchecked" json:"status"`
	CheckedAt             *time.Time `json:"checkedAt"`
	TelegramName          string     `gorm:"size:256" json:"telegramName"`
	Username              string     `gorm:"size:64" json:"username"`
	ProfileSyncedAt       *time.Time `json:"profileSyncedAt"`
	Avatar                []byte     `json:"avatar" swaggertype:"string" format:"byte"`
	AvatarKey             string     `gorm:"size:256" json:"-"`
	AvatarStatus          string     `gorm:"size:16" json:"avatarStatus"`
	ShortDescription      *string    `gorm:"size:120" json:"shortDescription"`
	Description           *string    `gorm:"size:512" json:"description"`
	DescriptionsCurrent   bool       `json:"descriptionsCurrent"`
	CanJoinGroups         *bool      `json:"canJoinGroups"`
	GroupPrivacy          *bool      `json:"groupPrivacy"`
	SupportsInlineQueries *bool      `json:"supportsInlineQueries"`
	HasMainWebApp         *bool      `json:"hasMainWebApp"`
	CanConnectToBusiness  *bool      `json:"canConnectToBusiness"`
}

// TgBot is hard-deleted so removed entries leave no stored token.
type TgBot struct {
	global.GVA_MODEL
	OwnerID        uint       `gorm:"not null;uniqueIndex:idx_tgbot_owner_bot" json:"-"`
	BotID          string     `gorm:"size:20;not null;uniqueIndex:idx_tgbot_owner_bot" json:"botId"`
	Name           string     `gorm:"size:64;not null" json:"name"`
	Note           string     `gorm:"size:300" json:"note"`
	APIMode        string     `gorm:"size:12;not null;default:cloud" json:"apiMode"`
	APISwitchFrom  string     `gorm:"size:12" json:"-"`
	APISwitchTo    string     `gorm:"size:12" json:"-"`
	APISwitchLease string     `gorm:"size:48" json:"-"`
	APISwitchUntil *time.Time `json:"-"`
	CloudAfter     *time.Time `json:"-"`
	Occupied       bool       `gorm:"-" json:"occupied"`
	SealedToken    []byte     `gorm:"not null" json:"-"`
	TgBotHealth    `gorm:"embedded"`
}

func (TgBot) TableName() string { return "telegram_bots" }
