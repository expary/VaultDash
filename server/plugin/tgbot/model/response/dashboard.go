package response

import "time"

// TgDashboard 只包含本账号的汇总及已核验频道的帖子指标。
type TgDashboard struct {
	AsOf         time.Time            `json:"asOf"`
	Bots         []TgDashboardBot     `json:"bots"`
	Groups       int64                `json:"groups"`
	Warehouses   int64                `json:"warehouses"`
	Resources    int64                `json:"resources"`
	Files        int64                `json:"files"`
	Bytes        int64                `json:"bytes"`
	Shares       int64                `json:"shares"`
	ActiveShares int64                `json:"activeShares"`
	Claims       int64                `json:"claims"`
	Recipients   int64                `json:"recipients"`
	Published    int64                `json:"published"`
	Queue        int64                `json:"queue"`
	Attention    int64                `json:"attention"`
	Trend        []TgDashboardDay     `json:"trend"`
	Channels     []TgDashboardChannel `json:"channels"`
}

type TgDashboardBot struct {
	ID       uint   `json:"ID"`
	Name     string `json:"name"`
	Username string `json:"username"`
	Status   string `json:"status"`
	Receiver string `json:"receiver"`
}

type TgDashboardDay struct {
	Date      string `json:"date"`
	Resources int64  `json:"resources"`
	Published int64  `json:"published"`
	Claims    int64  `json:"claims"`
}

type TgDashboardChannel struct {
	BotRecordIDs []uint            `json:"botRecordIds"`
	BotRecordID  uint              `json:"botRecordId"`
	ChatID       string            `json:"chatId"`
	Title        string            `json:"title"`
	Username     string            `json:"username"`
	Type         string            `json:"type"`
	Avatar       []byte            `json:"avatar" swaggertype:"string" format:"byte"`
	MemberCount  *int              `json:"memberCount"`
	CountCurrent bool              `json:"countCurrent"`
	CountAt      *time.Time        `json:"countAt"`
	Posts        []TgDashboardPost `json:"posts" gorm:"-"`
}

type TgDashboardPost struct {
	PostID    int64      `json:"postId"`
	Title     string     `json:"title"`
	PostedAt  time.Time  `json:"postedAt"`
	SyncedAt  *time.Time `json:"syncedAt"`
	Views     *int64     `json:"views"`
	Forwards  *int64     `json:"forwards"`
	Comments  *int64     `json:"comments"`
	Reactions *int64     `json:"reactions"`
}

type TgDashboardSyncResult struct {
	CountCurrent bool   `json:"countCurrent"`
	Requested    int    `json:"requested"`
	Updated      int    `json:"updated"`
	Status       string `json:"status"`
}
