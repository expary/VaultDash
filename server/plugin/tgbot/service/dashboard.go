package service

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	res "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"gorm.io/gorm"
)

// 看板查询只读本地快照。全量 Bot 选项用于切换，业务指标按选择的 Bot 过滤。
func (s *TgBotService) GetTgDashboard(ctx context.Context, owner uint, q request.TgDashboardQuery) (res.TgDashboard, error) {
	out := res.TgDashboard{AsOf: time.Now().UTC(), Bots: []res.TgDashboardBot{}, Channels: []res.TgDashboardChannel{}, Trend: make([]res.TgDashboardDay, 30)}
	if owner == 0 {
		return out, errMissing
	}
	db := s.db.WithContext(ctx)
	if db.Table("telegram_bots b").Select("b.id, b.name, b.username, b.status, COALESCE(f.status, 'stopped') AS receiver").
		Joins("LEFT JOIN telegram_file_configs f ON f.bot_record_id=b.id AND f.owner_id=b.owner_id").
		Where("b.owner_id=? AND b.deleted_at IS NULL", owner).Order("b.id").Scan(&out.Bots).Error != nil {
		return out, errStorage
	}
	if q.BotRecordID != 0 && !slices.ContainsFunc(out.Bots, func(b res.TgDashboardBot) bool { return b.ID == q.BotRecordID }) {
		return out, errMissing
	}

	scope := func(m any) *gorm.DB {
		query := db.Model(m).Where("owner_id = ?", owner)
		if q.BotRecordID != 0 {
			query = query.Where("bot_record_id = ?", q.BotRecordID)
		}
		return query
	}
	resources := scope(&model.TgResource{}).Where("status IN ?", []string{"ready", "paused"}).Session(&gorm.Session{})
	claims := scope(&model.TgDelivery{}).Where("status = ?", "success").Session(&gorm.Session{})
	tasks := scope(&model.TgPublishTask{}).Session(&gorm.Session{})
	// 主帖首次取得回执即计入发布，后续等待、补发回复及同帖重复回执均不增加主帖数。
	posted := tasks.Where("post_id > 0 AND posted_at IS NOT NULL AND chat_id <> ''").
		Select("chat_id, post_id, MIN(posted_at) AS posted_at").Group("chat_id, post_id")
	published := db.Table("(?) AS confirmed", posted).Session(&gorm.Session{})
	var totals struct{ Files, Size int64 }
	if scope(&model.TgWarehouse{}).Count(&out.Warehouses).Error != nil ||
		resources.Count(&out.Resources).Error != nil ||
		resources.Select("COALESCE(SUM(file_count),0) AS files, COALESCE(SUM(total_size),0) AS size").Scan(&totals).Error != nil ||
		scope(&model.TgShare{}).Count(&out.Shares).Error != nil ||
		shareQuery(db, owner, request.TgFileSearch{BotRecordID: q.BotRecordID, Status: "enabled"}).Count(&out.ActiveShares).Error != nil ||
		claims.Count(&out.Claims).Error != nil ||
		claims.Where("user_id <> ''").Distinct("user_id").Count(&out.Recipients).Error != nil ||
		published.Count(&out.Published).Error != nil ||
		tasks.Where("status NOT IN ?", []string{"success", "cancelled"}).Count(&out.Queue).Error != nil ||
		tasks.Where("status IN ?", []string{"failed", "uncertain"}).Count(&out.Attention).Error != nil {
		return out, errStorage
	}
	out.Files, out.Bytes = totals.Files, totals.Size

	start := publishMidnight(out.AsOf).AddDate(0, 0, 1-len(out.Trend))
	for i := range out.Trend {
		out.Trend[i].Date = start.AddDate(0, 0, i).In(publishBeijing).Format(time.DateOnly)
	}
	if dashboardTrend(resources, "created_at", start, out.AsOf, func(i int, n int64) { out.Trend[i].Resources = n }) != nil ||
		dashboardTrend(claims, "updated_at", start, out.AsOf, func(i int, n int64) { out.Trend[i].Claims = n }) != nil ||
		dashboardTrend(published, "posted_at", start, out.AsOf, func(i int, n int64) { out.Trend[i].Published = n }) != nil {
		return out, errStorage
	}
	if err := dashboardChannels(db, owner, q.BotRecordID, &out); err != nil {
		return out, err
	}
	return out, nil
}

// 固定 UTC 边界，在数据库内聚合，避免逐条加载领取记录或依赖数据库的会话时区。
func dashboardTrend(query *gorm.DB, column string, start, now time.Time, put func(int, int64)) error {
	var expr strings.Builder
	expr.WriteString("CASE ")
	var bounds []any
	for i := 1; i < 30; i++ {
		expr.WriteString("WHEN " + column + " < ? THEN " + strconv.Itoa(i-1) + " ")
		bounds = append(bounds, start.AddDate(0, 0, i))
	}
	expr.WriteString("ELSE 29 END AS day_index, COUNT(*) AS amount")
	var rows []struct {
		DayIndex int
		Amount   int64
	}
	if err := query.Select(expr.String(), bounds...).Where(column+" >= ? AND "+column+" <= ?", start, now).Group("day_index").Scan(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		put(r.DayIndex, r.Amount)
	}
	return nil
}

func dashboardChannels(db *gorm.DB, owner, bot uint, out *res.TgDashboard) error {
	groups := db.Model(&model.TgBotGroup{}).Where("bot_record_id IN (?)", db.Model(&model.TgBot{}).Select("id").Where("owner_id = ?", owner))
	if bot != 0 {
		groups = groups.Where("bot_record_id = ?", bot)
	}
	groups = groups.Session(&gorm.Session{})
	if groups.Where("type IN ?", []string{"group", "supergroup"}).Distinct("chat_id").Count(&out.Groups).Error != nil {
		return errStorage
	}
	var channels []model.TgBotGroup
	if groups.Select("bot_record_id, chat_id, title, username, type, avatar, member_count, count_current, count_at, verified_at").Where("type = ?", "channel").
		Order("verified_at DESC, bot_record_id, chat_id").Find(&channels).Error != nil {
		return errStorage
	}
	byChat := make(map[string]int)
	for _, g := range channels {
		at := memberCountAt(g)
		if i, ok := byChat[g.ChatID]; ok {
			ch := &out.Channels[i]
			ch.BotRecordIDs = append(ch.BotRecordIDs, g.BotRecordID)
			if g.MemberCount != nil && (ch.MemberCount == nil || (at != nil && (ch.CountAt == nil || at.After(*ch.CountAt)))) {
				ch.MemberCount, ch.CountAt, ch.CountCurrent, ch.BotRecordID = g.MemberCount, at, g.CountCurrent, g.BotRecordID
			}
			continue
		}
		byChat[g.ChatID] = len(out.Channels)
		out.Channels = append(out.Channels, res.TgDashboardChannel{BotRecordIDs: []uint{g.BotRecordID}, BotRecordID: g.BotRecordID, ChatID: g.ChatID, Title: g.Title, Username: g.Username, Type: g.Type, Avatar: g.Avatar, MemberCount: g.MemberCount, CountCurrent: g.CountCurrent, CountAt: at, Posts: []res.TgDashboardPost{}})
	}
	if len(byChat) == 0 {
		return nil
	}
	posts, err := dashboardPosts(db, owner, bot, "")
	if err != nil {
		return err
	}
	for _, row := range posts {
		if i, ok := byChat[row.ChatID]; ok {
			out.Channels[i].Posts = append(out.Channels[i].Posts, row.TgDashboardPost)
		}
	}
	slices.SortStableFunc(out.Channels, func(a, b res.TgDashboardChannel) int {
		if len(a.Posts) == 0 || len(b.Posts) == 0 {
			return len(b.Posts) - len(a.Posts)
		}
		return b.Posts[0].PostedAt.Compare(a.Posts[0].PostedAt)
	})
	return nil
}
