package service

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

const receiverPost = `{"update_id":1,"channel_post":{"message_id":102,"date":1710020000,"media_group_id":"album-1","chat":{"id":-1001234567890,"type":"channel"}}}`

func newDashboardReceiver(t *testing.T) *fileFixture {
	t.Helper()
	f := newFileFixture(t)
	until := time.Now().UTC().Add(time.Minute)
	f.cfg.Lease, f.cfg.LeaseUntil = "dashboard-receiver", &until
	require.NoError(t, f.s.db.Create(&f.cfg).Error)
	require.NoError(t, f.s.db.Create(&model.TgBotGroup{BotRecordID: f.bot.ID, ChatID: testChannel, Type: "channel"}).Error)
	return f
}

func TestDashboardReceiverInterruptedBatchAndReplay(t *testing.T) {
	f := newDashboardReceiver(t)
	ctx, db := t.Context(), f.s.db
	command, err := json.Marshal(f.message(2, "/new 测试合集"))
	require.NoError(t, err)
	batch := []json.RawMessage{[]byte(receiverPost), command}
	f.reply = func(method string, _ map[string]any) (int, string) {
		require.Equal(t, "getChat", method)
		return 429, `{"ok":false,"error_code":429,"parameters":{"retry_after":8}}`
	}
	require.ErrorIs(t, f.s.processFileBatch(ctx, f.bot, &f.cfg, mockToken, batch), telegramRateLimit(8))
	var restored model.TgFileConfig
	require.NoError(t, db.First(&restored, f.cfg.ID).Error)
	require.EqualValues(t, 2, restored.Offset)
	var post model.TgChannelPost
	require.NoError(t, db.Take(&post).Error)
	require.EqualValues(t, 102, post.PostID)
	require.Equal(t, "album-1", post.Album)
	synced := time.Now().UTC()
	require.NoError(t, db.Model(&post).Updates(map[string]any{"synced_at": synced, "views": 15}).Error)
	f.reply = nil
	require.NoError(t, f.s.processFileBatch(ctx, f.bot, &restored, mockToken, batch))
	require.EqualValues(t, 3, restored.Offset)
	// 编辑事件带着新的 update_id 再次到达，走真实的冲突处理分支。
	edits := []json.RawMessage{[]byte(`{"update_id":3,"edited_channel_post":{"message_id":102,"date":1710020000,"chat":{"id":-1001234567890,"type":"channel"}}}`)}
	require.NoError(t, f.s.processFileBatch(ctx, f.bot, &restored, mockToken, edits))
	require.NoError(t, f.s.processFileBatch(ctx, f.bot, &restored, mockToken, batch))
	var rows []model.TgChannelPost
	require.NoError(t, db.Find(&rows).Error)
	require.Len(t, rows, 1)
	require.Equal(t, "album-1", rows[0].Album)
	require.Equal(t, &synced, rows[0].SyncedAt)
	require.EqualValues(t, 15, *rows[0].Views)
}

func TestDashboardReceiverAlbumAfterMetricSync(t *testing.T) {
	f := newDashboardReceiver(t)
	ctx, db := t.Context(), f.s.db
	// 看板通过发布回执先拿到首条的指标，此时接收器尚未提供相册编号。
	posted, synced, views := time.Unix(1710020000, 0).UTC(), time.Now().UTC(), int64(42)
	require.NoError(t, db.Create(&model.TgPublishTask{OwnerID: f.bot.OwnerID, BotRecordID: f.bot.ID, ChatID: testChannel, PostID: 101, PostedAt: &posted, Title: "相册"}).Error)
	require.NoError(t, db.Create(&model.TgChannelPost{OwnerID: f.bot.OwnerID, BotRecordID: f.bot.ID, ChatID: testChannel, PostID: 101, PostedAt: posted, SyncedAt: &synced, Views: &views}).Error)
	batch := []json.RawMessage{
		[]byte(receiverPost),
		[]byte(`{"update_id":2,"channel_post":{"message_id":101,"date":1710020000,"media_group_id":"album-1","chat":{"id":-1001234567890,"type":"channel"}}}`),
	}
	require.NoError(t, f.s.processFileBatch(ctx, f.bot, &f.cfg, mockToken, batch))
	posts, err := dashboardPosts(db, f.bot.OwnerID, f.bot.ID, testChannel)
	require.NoError(t, err)
	require.Len(t, posts, 1)
	require.EqualValues(t, 101, posts[0].PostID)
	require.Equal(t, "相册", posts[0].Title)
	require.Equal(t, "album-1", posts[0].Album)
	require.Equal(t, &views, posts[0].Views)
	require.Equal(t, &synced, posts[0].SyncedAt)
}

func TestDashboardReceiverRollsBackPostAndPosition(t *testing.T) {
	for name, action := range map[string]string{
		"post":     "INSERT ON telegram_channel_posts",
		"position": "UPDATE OF next_update ON telegram_file_configs",
	} {
		t.Run(name, func(t *testing.T) {
			f := newDashboardReceiver(t)
			ctx, db := t.Context(), f.s.db
			batch := []json.RawMessage{[]byte(receiverPost)}
			require.NoError(t, db.Exec("CREATE TRIGGER reject_write BEFORE "+action+" BEGIN SELECT RAISE(ABORT, 'write failure'); END").Error)
			f.cfg.QueueEpoch++
			require.ErrorIs(t, f.s.processFileBatch(ctx, f.bot, &f.cfg, mockToken, batch), errStorage)
			require.Zero(t, f.cfg.Offset)
			var saved model.TgFileConfig
			require.NoError(t, db.First(&saved, f.cfg.ID).Error)
			require.Zero(t, saved.Offset)
			require.Zero(t, saved.QueueEpoch)
			var n int64
			require.NoError(t, db.Model(&model.TgChannelPost{}).Count(&n).Error)
			require.Zero(t, n)
			require.NoError(t, db.Exec("DROP TRIGGER reject_write").Error)
			require.NoError(t, f.s.processFileBatch(ctx, f.bot, &f.cfg, mockToken, batch))
			require.NoError(t, db.First(&saved, f.cfg.ID).Error)
			require.EqualValues(t, 2, saved.Offset)
			require.EqualValues(t, 1, saved.QueueEpoch)
			require.NoError(t, db.Model(&model.TgChannelPost{}).Count(&n).Error)
			require.EqualValues(t, 1, n)
		})
	}
}

func TestDashboardReceiverUnverifiedPostWaitsForBinding(t *testing.T) {
	f := newPublisher(t)
	ctx := t.Context()
	reply := f.reply
	f.reply = func(method string, _ map[string]any) (int, string) {
		require.Equal(t, "getChat", method)
		return 503, ""
	}
	batch := []json.RawMessage{
		[]byte(`{"update_id":1,"edited_channel_post":{"message_id":92,"date":1710020000,"chat":{"id":-201,"type":"channel"}}}`),
		[]byte(`{"update_id":2,"channel_post":{"message_id":93,"date":1710020001,"chat":{"id":-201,"type":"channel"}}}`),
		[]byte(`{"update_id":3}`),
	}
	require.NoError(t, f.s.processFileBatch(ctx, f.bot, &f.cfg, mockToken, batch))
	require.EqualValues(t, 4, f.cfg.Offset)
	q := request.TgDashboardSync{BotRecordID: f.bot.ID, ChatID: "-201"}
	_, err := f.s.SyncTgDashboardChannel(ctx, f.bot.OwnerID, q)
	require.ErrorIs(t, err, errMissing)
	hidden, err := dashboardPosts(f.s.db, f.bot.OwnerID, f.bot.ID, q.ChatID)
	require.NoError(t, err)
	require.Empty(t, hidden)
	require.Equal(t, []string{"getChat"}, f.calls)
	f.reply = reply
	_, err = f.s.VerifyTgBotGroup(ctx, f.bot.OwnerID, f.bot.ID, q.ChatID)
	require.NoError(t, err)
	visible, err := dashboardPosts(f.s.db, f.bot.OwnerID, f.bot.ID, q.ChatID)
	require.NoError(t, err)
	require.Len(t, visible, 2)
	require.EqualValues(t, 93, visible[0].PostID)
	require.EqualValues(t, 92, visible[1].PostID)
}
