package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	res "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const dashboardSocket = "/run/vaultdash-telegram-stats/stats.sock"

type dashboardStats struct {
	client *http.Client
	mu     sync.Mutex
	next   map[string]time.Time
}

func newDashboardStats() *dashboardStats {
	return &dashboardStats{next: make(map[string]time.Time), client: &http.Client{
		Timeout:       17 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", dashboardSocket)
		}},
	}}
}

// 同一个 Bot 和频道共用 30 秒冷却时间，防止重复打开页面触发大量请求。
func (d *dashboardStats) start(bot uint, chat string) bool {
	key := strconv.FormatUint(uint64(bot), 10) + ":" + chat
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	if d.next[key].After(now) {
		return false
	}
	for k, t := range d.next {
		if !t.After(now) {
			delete(d.next, k)
		}
	}
	d.next[key] = now.Add(30 * time.Second)
	return true
}

type dashboardMetric struct {
	ID                                   int64
	Views, Forwards, Comments, Reactions *int64
}

// 只向本机私有套接字发送已知帖子编号。外部错误、凭据及正文不进入响应或日志。
func (d *dashboardStats) read(ctx context.Context, token string, chat int64, username string, posts []dashboardPost) []dashboardMetric {
	if len(posts) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(posts))
	for _, p := range posts {
		ids = append(ids, p.PostID)
	}
	data, err := json.Marshal(struct {
		Token    string
		ChatID   int64
		Username string
		IDs      []int64
	}{token, chat, username, ids})
	if err != nil {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://localhost/posts", bytes.NewReader(data))
	if err != nil {
		return nil
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	var metrics []dashboardMetric
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&metrics) != nil || len(metrics) > len(posts) {
		return nil
	}
	return metrics
}

func dashboardBinding(db *gorm.DB, q request.TgDashboardSync) (model.TgBotGroup, error) {
	var g model.TgBotGroup
	err := db.Select("bot_record_id, chat_id, username, count_at, count_current, verified_at, member_count").Where("bot_record_id=? AND chat_id=? AND type='channel'", q.BotRecordID, q.ChatID).Take(&g).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return g, errMissing
	}
	if err != nil {
		return g, errStorage
	}
	return g, nil
}

// SyncTgDashboardChannel 仅同步本人已核验频道。网络请求在事务外进行，失败时保留上次成功的快照。
func (s *TgBotService) SyncTgDashboardChannel(ctx context.Context, owner uint, q request.TgDashboardSync) (res.TgDashboardSyncResult, error) {
	var result res.TgDashboardSyncResult
	chat, err := strconv.ParseInt(q.ChatID, 10, 64)
	if err != nil || chat >= 0 || owner == 0 || q.BotRecordID == 0 {
		return result, errMissing
	}
	bot, err := s.findBot(ctx, owner, q.BotRecordID)
	if err != nil {
		return result, err
	}
	db := s.db.WithContext(ctx)
	group, err := dashboardBinding(db, q)
	if err != nil {
		return result, err
	}
	if !s.stats.start(bot.ID, q.ChatID) {
		result.CountCurrent = group.CountCurrent
		result.Status = "cached"
		return result, nil
	}
	id, raw, err := s.openToken(bot.SealedToken)
	defer clear(raw)
	if err != nil || id != bot.BotID {
		return result, errToken
	}
	posts, err := dashboardPosts(db, owner, bot.ID, q.ChatID)
	if err != nil {
		return result, err
	}
	wanted := make(map[int64]dashboardPost, len(posts))
	for _, p := range posts {
		wanted[p.PostID] = p
	}
	result.Requested = len(posts)
	remote, cancel := context.WithTimeout(ctx, 23*time.Second)
	defer cancel()
	token := string(raw)
	count := s.readMemberCount(remote, token, chat)
	result.CountCurrent = count.value != nil
	metrics := s.stats.read(remote, token, chat, group.Username, posts)
	synced := time.Now().UTC()
	var updates []model.TgChannelPost
	for _, m := range metrics {
		p, ok := wanted[m.ID]
		if !ok || m.Views == nil || *m.Views < 0 || (m.Forwards != nil && *m.Forwards < 0) || (m.Comments != nil && *m.Comments < 0) || (m.Reactions != nil && *m.Reactions < 0) {
			continue
		}
		delete(wanted, m.ID)
		updates = append(updates, model.TgChannelPost{OwnerID: owner, BotRecordID: bot.ID, ChatID: q.ChatID, PostID: m.ID, PostedAt: p.PostedAt, Album: p.Album, SyncedAt: &synced, Views: m.Views, Forwards: m.Forwards, Comments: m.Comments, Reactions: m.Reactions})
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		lock := clause.Locking{Strength: "UPDATE"}
		var current model.TgBot
		if e := tx.Clauses(lock).Select("id").Where("id=? AND owner_id=? AND sealed_token=?", bot.ID, owner, bot.SealedToken).Take(&current).Error; e != nil {
			return e
		}
		g, e := dashboardBinding(tx.Clauses(lock), q)
		if e != nil {
			return e
		}
		count.merge(g, &g)
		if e = tx.Model(&g).Select("member_count", "count_current", "count_at").Updates(&g).Error; e != nil {
			return e
		}
		if len(updates) == 0 {
			return nil
		}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "bot_record_id"}, {Name: "chat_id"}, {Name: "post_id"}}, DoUpdates: clause.AssignmentColumns([]string{"synced_at", "views", "forwards", "comments", "reactions"})}).CreateInBatches(&updates, 50).Error
	})
	if errors.Is(err, errMissing) || errors.Is(err, gorm.ErrRecordNotFound) {
		return result, errMissing
	}
	if err != nil {
		return result, errStorage
	}
	result.Updated = len(updates)
	switch {
	case !result.CountCurrent && result.Updated == 0:
		result.Status = "unavailable"
	case result.Requested == 0:
		result.Status = "no_posts"
	case !result.CountCurrent || result.Updated < result.Requested:
		result.Status = "partial"
	default:
		result.Status = "ok"
	}
	return result, nil
}
