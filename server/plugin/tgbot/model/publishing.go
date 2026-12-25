package model

import "time"

// 分类和订阅均绑定本地 Bot，分类名称只在收录时用来识别标签。
type TgPublishCategory struct {
	ID          uint      `gorm:"primaryKey" json:"ID"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	OwnerID     uint      `gorm:"not null;index" json:"-"`
	BotRecordID uint      `gorm:"not null;index;uniqueIndex:idx_publish_category" json:"botRecordId"`
	Name        string    `gorm:"size:32;not null;uniqueIndex:idx_publish_category" json:"name"`
}

func (TgPublishCategory) TableName() string { return "telegram_publish_categories" }

type TgPublishTarget struct {
	ID              uint       `gorm:"primaryKey" json:"ID"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
	OwnerID         uint       `gorm:"not null;index" json:"-"`
	BotRecordID     uint       `gorm:"not null;index;uniqueIndex:idx_publish_target" json:"botRecordId"`
	ChatID          string     `gorm:"size:20;not null;uniqueIndex:idx_publish_target" json:"chatId"`
	Title           string     `gorm:"size:256" json:"title"`
	Type            string     `gorm:"size:16" json:"type"`
	DiscussionID    string     `gorm:"size:20" json:"discussionId"`
	DiscussionTitle string     `gorm:"size:256" json:"discussionTitle"`
	Enabled         bool       `json:"enabled"`
	AvailableAt     *time.Time `json:"-"`

	Group      *TgChatProfile `json:"group" gorm:"-"`
	Discussion *TgChatProfile `json:"discussion" gorm:"-"`
}

func (TgPublishTarget) TableName() string { return "telegram_publish_targets" }

type TgPublishTemplate struct {
	CommentKeyword  string    `gorm:"size:32" json:"commentKeyword"`
	ID              uint      `gorm:"primaryKey" json:"ID"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
	OwnerID         uint      `gorm:"not null;index" json:"-"`
	BotRecordID     uint      `gorm:"not null;index;uniqueIndex:idx_publish_template" json:"botRecordId"`
	Name            string    `gorm:"size:64;not null;uniqueIndex:idx_publish_template" json:"name"`
	Body            string    `gorm:"type:text" json:"body"`
	Mode            string    `gorm:"size:12" json:"mode"`
	PhotoCount      int       `json:"photoCount"`
	VideoLimit      int       `json:"videoLimit"`
	Protect         bool      `json:"protect"`
	IntervalSeconds int       `json:"intervalSeconds"`
}

func (TgPublishTemplate) TableName() string { return "telegram_publish_templates" }

// TgPublishSlot 按北京时间每天重复，预览图和文案合计一条主帖，回复不占名额。
type TgPublishSlot struct {
	Time  string `json:"time" example:"09:00"`
	Count int    `json:"count" minimum:"1" maximum:"1000" example:"2"`
}

// 一个目标只有一条订阅，匹配多个分类时使用同一模板，避免冲突和重复发送。
type TgPublishRule struct {
	ID            uint            `gorm:"primaryKey" json:"ID"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
	OwnerID       uint            `gorm:"not null;index" json:"-"`
	BotRecordID   uint            `gorm:"not null;index" json:"botRecordId"`
	TargetID      uint            `gorm:"not null;uniqueIndex" json:"targetId"`
	TemplateID    uint            `gorm:"not null;index" json:"templateId"`
	CategoryIDs   []uint          `gorm:"serializer:json;type:text" json:"categoryIds"`
	AllCategories bool            `gorm:"not null;default:false" json:"allCategories"`
	Automatic     bool            `json:"automatic"`
	Schedule      []TgPublishSlot `gorm:"serializer:json;type:text" json:"schedule"`
	Enabled       bool            `json:"enabled"`
}

func (TgPublishRule) TableName() string { return "telegram_publish_rules" }

// 手动编排与仓库的原始合集分开保存。
type TgPublishSelection struct {
	CommentKeyword string    `gorm:"size:32" json:"commentKeyword"`
	ID             uint      `gorm:"primaryKey" json:"ID"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
	OwnerID        uint      `gorm:"not null;index" json:"-"`
	BotRecordID    uint      `gorm:"not null;index" json:"botRecordId"`
	ResourceID     uint      `gorm:"not null;uniqueIndex" json:"resourceId"`
	Direct         bool      `gorm:"not null;default:false" json:"direct"`
	Caption        string    `gorm:"type:text" json:"caption"`
	TargetIDs      []uint    `gorm:"serializer:json;type:text" json:"targetIds"`
	ReplyPhotoIDs  []uint    `gorm:"serializer:json;type:text" json:"replyPhotoIds"`
	CategoryIDs    []uint    `gorm:"serializer:json;type:text" json:"categoryIds"`
	PhotoIDs       []uint    `gorm:"serializer:json;type:text" json:"photoIds"`
	VideoIDs       []uint    `gorm:"serializer:json;type:text" json:"videoIds"`
	Title          string    `gorm:"size:128" json:"title"`
	Description    string    `gorm:"type:text" json:"description"`
}

func (TgPublishSelection) TableName() string { return "telegram_publish_selections" }

// 确认后冻结各目标的实际文案与有序媒体 ID。任务中不保存 Token、原始消息或 file_id。
type TgPublishTask struct {
	CommentKeyword  string    `gorm:"size:32" json:"commentKeyword"`
	ID              uint      `gorm:"primaryKey" json:"ID"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
	OwnerID         uint      `gorm:"not null;index" json:"-"`
	BotRecordID     uint      `gorm:"not null;index" json:"botRecordId"`
	ResourceID      uint      `gorm:"not null;index" json:"resourceId"`
	TargetID        uint      `gorm:"not null;index;index:idx_publish_schedule" json:"targetId"`
	RuleID          uint      `gorm:"not null;index" json:"ruleId"`
	TemplateID      uint      `gorm:"not null;index" json:"templateId"`
	Title           string    `gorm:"size:128" json:"title"`
	TargetTitle     string    `gorm:"size:256" json:"targetTitle"`
	ChatID          string    `gorm:"size:20" json:"chatId"`
	DiscussionID    string    `gorm:"size:20;index:idx_comment_thread" json:"discussionId"`
	Caption         string    `gorm:"type:text" json:"caption"`
	Mode            string    `gorm:"size:12" json:"mode"`
	TemplateName    string    `gorm:"size:64" json:"templateName"`
	Categories      []string  `gorm:"serializer:json;type:text" json:"categories"`
	PhotoIDs        []uint    `gorm:"serializer:json;type:text" json:"photoIds"`
	ReplyPhotoIDs   []uint    `gorm:"serializer:json;type:text" json:"replyPhotoIds"`
	VideoIDs        []uint    `gorm:"serializer:json;type:text" json:"videoIds"`
	Protect         bool      `json:"protect"`
	Automatic       bool      `json:"automatic"`
	IntervalSeconds int       `json:"intervalSeconds"`
	ShareID         uint      `json:"-"`
	ShareURL        string    `gorm:"size:256" json:"-"`
	// 每组为一次回复，单个文件独占一组。升级前的任务为 NULL，按原有顺序逐条发送。
	ReplyBatches [][]uint `gorm:"serializer:json;type:text" json:"replyBatches"`
	// 只有定时定量的自动任务冻结计划。人工任务、即时任务和升级前的记录保持原行为。
	Schedule []TgPublishSlot `gorm:"serializer:json;type:text" json:"-"`
	// 取消且从未对外提交的任务释放唯一键，已发主帖或回执不明的任务始终保留。
	DedupeKey      *string    `gorm:"size:80;uniqueIndex" json:"-"`
	Status         string     `gorm:"size:16;index:idx_publish_due" json:"status"`
	Version        uint       `gorm:"not null;default:1" json:"version"`
	NextAt         time.Time  `gorm:"index:idx_publish_due" json:"nextAt"`
	ScheduledAt    time.Time  `gorm:"index:idx_publish_schedule" json:"scheduledAt"`
	WaitSince      *time.Time `json:"-"`
	PostedAt       *time.Time `json:"postedAt"`
	PostID         int64      `json:"postId"`
	ReplyID        int64      `gorm:"index:idx_comment_thread" json:"replyId"`
	SentVideos     int        `json:"sentVideos"`
	SentPhotos     int        `gorm:"not null;default:0" json:"sentPhotos"`
	LastError      string     `gorm:"size:256" json:"lastError"`
	Lease          string     `gorm:"size:48" json:"-"`
	PendingReceipt bool       `json:"-"`

	Group      *TgChatProfile `json:"group" gorm:"-"`
	Discussion *TgChatProfile `json:"discussion" gorm:"-"`
}

func (TgPublishTask) TableName() string { return "telegram_publish_tasks" }

// 转发可能比 sendMediaGroup 的响应更早到达，同一条更新可安全重放。
type TgPublishForward struct {
	ID           uint      `gorm:"primaryKey" json:"ID"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
	OwnerID      uint      `gorm:"not null;index" json:"-"`
	BotRecordID  uint      `gorm:"not null;index;uniqueIndex:idx_publish_forward" json:"botRecordId"`
	ChannelID    string    `gorm:"size:20;not null;uniqueIndex:idx_publish_forward"`
	DiscussionID string    `gorm:"size:20;not null;uniqueIndex:idx_publish_forward;index:idx_forward_thread"`
	PostID       int64     `gorm:"not null;uniqueIndex:idx_publish_forward"`
	ReplyID      int64     `gorm:"index:idx_forward_thread"`
}

func (TgPublishForward) TableName() string { return "telegram_publish_forwards" }

// 每条真实评论有自己的私聊入口。旧入口没有讨论组和评论编号，只继续提供领取。
type TgCommentLink struct {
	ID           uint       `gorm:"primaryKey"`
	CreatedAt    time.Time  `gorm:"index"`
	OwnerID      uint       `gorm:"not null"`
	BotRecordID  uint       `gorm:"not null;index:idx_comment_due;index:idx_comment_user;uniqueIndex:idx_comment_message;index:idx_comment_notice"`
	TaskID       uint       `gorm:"not null"`
	PostID       int64      `gorm:"not null"`
	UserID       string     `gorm:"size:20;not null;index:idx_comment_user"`
	DiscussionID string     `gorm:"size:20;uniqueIndex:idx_comment_message"`
	RootID       int64      // 核对早到评论所属的讨论组根消息。
	CommentID    int64      `gorm:"uniqueIndex:idx_comment_message"`
	Code         string     `gorm:"size:26;not null;uniqueIndex"`
	Status       string     `gorm:"size:12;index:idx_comment_due"`
	NextAt       time.Time  `gorm:"index:idx_comment_due"`
	NoticeState  string     `gorm:"size:12;index:idx_comment_notice"`
	NoticeAt     *time.Time `gorm:"index:idx_comment_notice"`
	NoticeID     int64
	NoticeUntil  *time.Time // 提示的删除期限独立于领取入口。
}

func (TgCommentLink) TableName() string { return "telegram_comment_links" }

func publishModels() []any {
	return []any{&TgPublishCategory{}, &TgPublishTarget{}, &TgPublishTemplate{}, &TgPublishRule{}, &TgPublishSelection{}, &TgPublishTask{}, &TgPublishForward{}, &TgCommentLink{}, &TgChannelPost{}}
}
