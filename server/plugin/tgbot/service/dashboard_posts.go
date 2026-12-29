package service

import (
	"slices"
	"strconv"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	res "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const dashboardPostLimit = 100

type dashboardPost struct {
	ChatID              string
	Album               string
	res.TgDashboardPost `gorm:"embedded"`
}

// 从发布回执和已收到的频道更新中各取最近的主帖。仅关联当前账号仍绑定的频道，
// 讨论组的自动转发、回复和私密群发帖不会进入频道统计。
func dashboardPosts(db *gorm.DB, owner, bot uint, chat string) ([]dashboardPost, error) {
	source := func(table string) *gorm.DB {
		query := db.Table(table+" p").
			Joins("JOIN telegram_bots b ON b.id=p.bot_record_id AND b.owner_id=p.owner_id AND b.deleted_at IS NULL").
			Joins("JOIN telegram_bot_groups g ON g.bot_record_id=p.bot_record_id AND g.chat_id=p.chat_id AND g.type='channel'").
			Where("p.owner_id=? AND p.post_id>0 AND p.posted_at IS NOT NULL", owner)
		if bot != 0 {
			query = query.Where("p.bot_record_id=?", bot)
		}
		if chat != "" {
			query = query.Where("p.chat_id=?", chat)
		}
		return query
	}
	tasks := source("telegram_publish_tasks").Select("p.chat_id,p.post_id,p.title,p.posted_at,DENSE_RANK() OVER (PARTITION BY p.chat_id ORDER BY p.post_id DESC) AS position_no")
	// 同一条消息在不同 Bot 下可能只有一份快照带相册编号。先统一分组，再取最近 100 个主帖。
	album := "p.album"
	if bot == 0 {
		album = "MAX(p.album) OVER (PARTITION BY p.chat_id,p.post_id)"
	}
	snapshots := source("telegram_channel_posts").Select("p.chat_id,p.post_id," + album + " AS album,p.posted_at,p.synced_at,p.views,p.forwards,p.comments,p.reactions")
	grouped := db.Table("(?) AS posts", snapshots).Select(`posts.*,
        CASE WHEN album <> '' THEN MIN(post_id) OVER (PARTITION BY chat_id,album) ELSE post_id END AS main_id`)
	ranked := db.Table("(?) AS known", grouped).Select("known.*, DENSE_RANK() OVER (PARTITION BY chat_id ORDER BY main_id DESC) AS position_no")
	var receipts, known []dashboardPost
	if db.Table("(?) AS receipts", tasks).Where("position_no<=?", dashboardPostLimit).Scan(&receipts).Error != nil ||
		db.Table("(?) AS ranked", ranked).Where("position_no<=?", dashboardPostLimit).Scan(&known).Error != nil {
		return nil, errStorage
	}
	type key struct {
		chat string
		id   int64
	}
	byID := make(map[key]dashboardPost)
	albums := make(map[string]key)
	for _, p := range known {
		k := key{p.ChatID, p.PostID}
		old, exists := byID[k]
		if !exists || (p.SyncedAt != nil && (old.SyncedAt == nil || p.SyncedAt.After(*old.SyncedAt))) {
			byID[k] = p
		}
		if p.Album != "" {
			a := p.ChatID + ":" + p.Album
			if first, ok := albums[a]; !ok || k.id < first.id {
				albums[a] = k
			}
		}
	}
	for _, p := range receipts {
		k := key{p.ChatID, p.PostID}
		if saved, ok := byID[k]; ok {
			if saved.Title == "" {
				saved.Title = p.Title
			}
			byID[k] = saved
		} else {
			byID[k] = p
		}
	}
	for k, p := range byID {
		if p.Album == "" {
			continue
		}
		first := albums[p.ChatID+":"+p.Album]
		if first == k {
			continue
		}
		if main := byID[first]; main.Title == "" && p.Title != "" {
			main.Title = p.Title
			byID[first] = main
		}
		delete(byID, k)
	}
	rows := make([]dashboardPost, 0, len(byID))
	for _, p := range byID {
		rows = append(rows, p)
	}
	slices.SortFunc(rows, func(a, b dashboardPost) int {
		if n := b.PostedAt.Compare(a.PostedAt); n != 0 {
			return n
		}
		return int(b.PostID - a.PostID)
	})
	counts := make(map[string]int)
	return slices.DeleteFunc(rows, func(p dashboardPost) bool { counts[p.ChatID]++; return counts[p.ChatID] > dashboardPostLimit }), nil
}

// 未核验的频道只暂存帖子元数据，dashboardPosts 关联有效绑定后才展示或同步指标。
func rememberChannelPost(tx *gorm.DB, cfg model.TgFileConfig, p *chatEvent) error {
	if p.ID <= 0 || p.ID > 2147483647 || p.Date <= 0 || len(p.Album) > 80 || p.Chat.Type != "channel" || p.Chat.ID >= 0 {
		return nil
	}
	row := model.TgChannelPost{
		OwnerID: cfg.OwnerID, BotRecordID: cfg.BotRecordID, ChatID: strconv.FormatInt(p.Chat.ID, 10),
		PostID: p.ID, PostedAt: time.Unix(p.Date, 0).UTC(), Album: p.Album,
	}
	// 发布回执可能先于接收器同步指标。只补缺失的相册编号，保留已知分组和计数。
	conflict := clause.OnConflict{DoNothing: true}
	if row.Album != "" {
		conflict = clause.OnConflict{
			Columns: []clause.Column{{Name: "bot_record_id"}, {Name: "chat_id"}, {Name: "post_id"}},
			DoUpdates: clause.Assignments(map[string]any{
				"album": gorm.Expr("COALESCE(NULLIF(telegram_channel_posts.album, ''), ?)", row.Album),
			}),
		}
	}
	return fileResult(tx.Clauses(conflict).Create(&row).Error)
}
