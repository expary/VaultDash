package service

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const testChannel = "-1001234567890"

func TestDashboardTotalsTrendsAndScope(t *testing.T) {
	f := newFileFixture(t)
	s := f.s
	id := f.bot.ID
	db := s.db
	start := publishMidnight(time.Now()).Add(-24 * time.Hour)
	before := start.Add(-time.Second)
	r := model.TgResource{OwnerID: 10, BotRecordID: id, Status: "ready", CreatedAt: start, FileCount: 4, TotalSize: 9876}
	require.NoError(t, db.Create(&r).Error)
	require.NoError(t, db.Create(&model.TgResource{OwnerID: 10, BotRecordID: id, Status: "draft", FileCount: 9}).Error)
	require.NoError(t, db.Create(&model.TgShare{OwnerID: 10, ResourceID: r.ID, BotRecordID: id, Code: "enabled", Enabled: true}).Error)
	for i, status := range []string{"success", "success", "failed"} {
		require.NoError(t, db.Create(&model.TgDelivery{OwnerID: 10, BotRecordID: id, Status: status, UserID: "47", UpdateID: int64(i + 1), UpdatedAt: before}).Error)
	}
	for chat, kind := range map[string]string{testChannel: "channel", "-1003210000000": "supergroup"} {
		require.NoError(t, db.Create(&model.TgBotGroup{BotRecordID: id, ChatID: chat, Type: kind}).Error)
		for _, status := range []string{"success", "failed"} {
			require.NoError(t, db.Create(&model.TgPublishTask{OwnerID: 10, BotRecordID: id, ChatID: chat, PostID: 10, PostedAt: &start, ReplyID: 15, Title: "测试", Status: status}).Error)
		}
	}
	require.NoError(t, db.Create(&model.TgPublishTask{OwnerID: 10, BotRecordID: id, Status: "cancelled"}).Error)
	got, err := s.GetTgDashboard(t.Context(), 10, request.TgDashboardQuery{})
	require.NoError(t, err)
	require.Len(t, got.Bots, 1)
	require.Len(t, got.Channels, 1)
	require.EqualValues(t, 1, got.Groups)
	require.Len(t, got.Channels[0].Posts, 1)
	require.Equal(t, "测试", got.Channels[0].Posts[0].Title)
	require.Nil(t, got.Channels[0].Posts[0].Views)
	require.EqualValues(t, 1, got.Resources)
	require.EqualValues(t, 9876, got.Bytes)
	require.EqualValues(t, 4, got.Files)
	require.EqualValues(t, 1, got.Warehouses)
	require.EqualValues(t, 1, got.ActiveShares)
	require.EqualValues(t, 2, got.Claims)
	require.EqualValues(t, 1, got.Recipients)
	require.EqualValues(t, 2, got.Published)
	require.EqualValues(t, 2, got.Queue)
	require.EqualValues(t, 2, got.Attention)
	require.Len(t, got.Trend, 30)
	require.EqualValues(t, 1, got.Trend[28].Resources)
	require.EqualValues(t, 2, got.Trend[28].Published)
	require.EqualValues(t, 2, got.Trend[27].Claims)
	_, err = s.GetTgDashboard(t.Context(), 11, request.TgDashboardQuery{BotRecordID: id})
	require.ErrorIs(t, err, errMissing)
	other, err := s.GetTgDashboard(t.Context(), 11, request.TgDashboardQuery{})
	require.NoError(t, err)
	require.Empty(t, other.Channels)
	require.Zero(t, other.Claims)
	require.Zero(t, other.Resources)
}

func TestDashboardReceiverAlbumSyncAndFailure(t *testing.T) {
	f := newFileFixture(t)
	s := f.s
	id := f.bot.ID
	require.NoError(t, s.db.Create(&model.TgBotGroup{BotRecordID: id, ChatID: testChannel, Type: "channel", Username: "photo_channel"}).Error)
	until := time.Now().UTC().Add(time.Minute)
	f.cfg.LeaseUntil = &until
	require.NoError(t, s.db.Create(&f.cfg).Error)
	require.NoError(t, s.processFileBatch(t.Context(), f.bot, &f.cfg, "", []json.RawMessage{
		[]byte(`{"update_id":1,"channel_post":{"message_id":102,"date":1710020000,"media_group_id":"a","chat":{"id":-1001234567890,"type":"channel"}}}`),
		[]byte(`{"update_id":2,"channel_post":{"message_id":101,"date":1710020000,"media_group_id":"a","chat":{"id":-1001234567890,"type":"channel"}}}`),
		[]byte(`{"update_id":3,"edited_channel_post":{"message_id":101,"date":1710020000,"media_group_id":"a","chat":{"id":-1001234567890,"type":"channel"}}}`),
	}))
	require.Empty(t, f.calls)
	q := request.TgDashboardSync{BotRecordID: id, ChatID: testChannel}
	_, err := s.SyncTgDashboardChannel(t.Context(), 11, q)
	require.ErrorIs(t, err, errMissing)
	_, err = s.SyncTgDashboardChannel(t.Context(), 10, request.TgDashboardSync{BotRecordID: id, ChatID: "-123"})
	require.ErrorIs(t, err, errMissing)
	f.reply = func(method string, _ map[string]any) (int, string) {
		require.Equal(t, "getChatMemberCount", method)
		return 200, `{"ok":true,"result":52}`
	}
	s.stats.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "/posts", r.URL.Path)
		var req struct {
			IDs      []int64
			ChatID   int64
			Username string
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		require.Equal(t, "photo_channel", req.Username)
		require.Equal(t, []int64{101}, req.IDs)
		require.EqualValues(t, -1001234567890, req.ChatID)
		return testTelegramReply(200, `[{"ID":101,"Views":0,"Forwards":1,"Reactions":0}]`)
	})
	result, err := s.SyncTgDashboardChannel(t.Context(), 10, q)
	require.NoError(t, err)
	require.Equal(t, "ok", result.Status)
	again, err := s.SyncTgDashboardChannel(t.Context(), 10, q)
	require.NoError(t, err)
	require.Equal(t, "cached", again.Status)
	// 关闭原数据库连接并重建服务，确保失败后读到的是持久化快照。
	saved, err := s.GetTgDashboard(t.Context(), 10, request.TgDashboardQuery{BotRecordID: id})
	require.NoError(t, err)
	require.Len(t, saved.Channels, 1)
	require.Len(t, saved.Channels[0].Posts, 1)
	require.True(t, saved.Channels[0].CountCurrent)
	var filename string
	require.NoError(t, s.db.Raw("SELECT file FROM pragma_database_list WHERE name = 'main'").Row().Scan(&filename))
	require.NotEmpty(t, filename)
	conn, err := s.db.DB()
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	reopened, err := gorm.Open(sqlite.Open(filename), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	newConn, err := reopened.DB()
	require.NoError(t, err)
	t.Cleanup(func() { newConn.Close() })
	s, err = NewTgBotService(reopened)
	require.NoError(t, err)
	s.client.Transport = testTransport(func(*http.Request) (*http.Response, error) { return testTelegramReply(503, "") })
	s.stats.client.Transport = testTransport(func(*http.Request) (*http.Response, error) { return testTelegramReply(503, "") })
	result, err = s.SyncTgDashboardChannel(t.Context(), 10, q)
	require.NoError(t, err)
	require.Equal(t, "unavailable", result.Status)
	got, err := s.GetTgDashboard(t.Context(), 10, request.TgDashboardQuery{BotRecordID: id})
	require.NoError(t, err)
	require.Len(t, got.Channels, 1)
	ch := got.Channels[0]
	require.False(t, ch.CountCurrent)
	require.Equal(t, 52, *ch.MemberCount)
	require.NotNil(t, ch.CountAt)
	require.Equal(t, saved.Channels[0].CountAt, ch.CountAt)
	require.Len(t, ch.Posts, 1)
	p := ch.Posts[0]
	require.NotNil(t, p.SyncedAt)
	require.Equal(t, saved.Channels[0].Posts[0].SyncedAt, p.SyncedAt)
	require.EqualValues(t, 101, p.PostID)
	require.NotNil(t, p.Views)
	require.Zero(t, *p.Views)
	require.Nil(t, p.Comments)
	require.EqualValues(t, 1, *p.Forwards)
}

func TestDashboardChannelDedupAndLimit(t *testing.T) {
	s, id := groupStore(t)
	other := model.TgBot{OwnerID: 10, BotID: "98765", SealedToken: []byte("test")}
	require.NoError(t, s.db.Create(&other).Error)
	for _, bot := range []uint{id, other.ID} {
		require.NoError(t, s.db.Create(&model.TgBotGroup{BotRecordID: bot, ChatID: testChannel, Type: "channel"}).Error)
	}
	now := time.Now().UTC()
	var rows []model.TgChannelPost
	for i := 1; i <= 107; i++ {
		rows = append(rows, model.TgChannelPost{OwnerID: 10, BotRecordID: id, ChatID: testChannel, PostID: int64(i), PostedAt: now})
	}
	require.NoError(t, s.db.CreateInBatches(rows, 50).Error)
	n := int64(8)
	require.NoError(t, s.db.Create(&model.TgChannelPost{OwnerID: 10, BotRecordID: other.ID, ChatID: testChannel, PostID: 107, PostedAt: now, SyncedAt: &now, Views: &n}).Error)
	got, err := s.GetTgDashboard(t.Context(), 10, request.TgDashboardQuery{})
	require.NoError(t, err)
	require.Len(t, got.Channels, 1)
	require.Len(t, got.Channels[0].Posts, 100)
	require.EqualValues(t, n, *got.Channels[0].Posts[0].Views)
	got, err = s.GetTgDashboard(t.Context(), 10, request.TgDashboardQuery{BotRecordID: other.ID})
	require.NoError(t, err)
	require.Len(t, got.Channels[0].Posts, 1)
}

func TestDashboardSharedAlbumCountsOnceBeforeLimit(t *testing.T) {
	s, id := groupStore(t)
	other := model.TgBot{OwnerID: 10, BotID: "98765", SealedToken: []byte("test")}
	require.NoError(t, s.db.Create(&other).Error)
	for _, bot := range []uint{id, other.ID} {
		require.NoError(t, s.db.Create(&model.TgBotGroup{BotRecordID: bot, ChatID: testChannel, Type: "channel"}).Error)
	}
	// 一个 Bot 已收到完整相册，另一个只记录了相册内一条消息，尚无分组编号。
	now := time.Now().UTC()
	var rows []model.TgChannelPost
	for i := 1; i <= dashboardPostLimit+2; i++ {
		row := model.TgChannelPost{OwnerID: 10, BotRecordID: id, ChatID: testChannel, PostID: int64(i), PostedAt: now}
		if i > dashboardPostLimit {
			row.Album = "album"
		}
		rows = append(rows, row)
	}
	last := rows[len(rows)-1]
	last.BotRecordID, last.Album = other.ID, ""
	require.NoError(t, s.db.CreateInBatches(append(rows, last), 50).Error)
	posts, err := dashboardPosts(s.db, 10, 0, testChannel)
	require.NoError(t, err)
	require.Len(t, posts, dashboardPostLimit)
	require.EqualValues(t, dashboardPostLimit+1, posts[0].PostID)
	require.EqualValues(t, 2, posts[len(posts)-1].PostID)
	filtered, err := dashboardPosts(s.db, 10, other.ID, testChannel)
	require.NoError(t, err)
	require.Len(t, filtered, 1)
	require.Equal(t, last.PostID, filtered[0].PostID)
}
