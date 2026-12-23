package response

import (
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
)

type TgPublishRuleInfo struct {
	model.TgPublishRule
	Type         string   `json:"type"`
	TargetTitle  string   `json:"targetTitle"`
	ChatID       string   `json:"chatId"`
	TemplateName string   `json:"templateName"`
	Categories   []string `json:"categories" gorm:"-"`

	Group *model.TgChatProfile `json:"group" gorm:"-"`
}
type TgPublishResource struct {
	model.TgResource
	TaskCount  int      `json:"taskCount"`
	Categories []string `json:"categories" gorm:"-"`
}
type TgPublishMedia struct {
	ID       uint   `json:"ID"`
	Position int    `json:"position"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	FileSize int64  `json:"fileSize"`
}
type TgPublishRoute struct {
	CommentKeyword  string   `json:"commentKeyword"`
	TargetID        uint     `json:"targetId"`
	TargetTitle     string   `json:"targetTitle"`
	ChatID          string   `json:"chatId"`
	DiscussionID    string   `json:"discussionId"`
	DiscussionTitle string   `json:"discussionTitle"`
	RuleID          uint     `json:"ruleId"`
	Automatic       bool     `json:"automatic"`
	TemplateID      uint     `json:"templateId"`
	TemplateName    string   `json:"templateName"`
	Categories      []string `json:"categories"`
	Mode            string   `json:"mode"`
	Caption         string   `json:"caption"`
	PhotoIDs        []uint   `json:"photoIds"`
	ReplyPhotoIDs   []uint   `json:"replyPhotoIds"`
	VideoIDs        []uint   `json:"videoIds"`
	ReplyBatches    [][]uint `json:"replyBatches"`
	Protect         bool     `json:"protect"`
	IntervalSeconds int      `json:"intervalSeconds"`
	Blocked         string   `json:"blocked"`

	Group      *model.TgChatProfile `json:"group"`
	Discussion *model.TgChatProfile `json:"discussion"`
}
type TgPublishPreview struct {
	Version    string                    `json:"version"`
	Content    request.TgPublishContent  `json:"content"`
	Categories []model.TgPublishCategory `json:"categories"`
	Media      []TgPublishMedia          `json:"media"`
	Routes     []TgPublishRoute          `json:"routes"`
}
