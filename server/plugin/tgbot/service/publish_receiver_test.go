package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/stretchr/testify/require"
)

func TestPublishReceiverFirstBatchRecovery(t *testing.T) {
	f := newPublisher(t)
	ctx, db := t.Context(), f.s.db
	channel := f.target("-201", true)
	f.target("-202", true) // 同一讨论组不会在重启时又收到独立主帖。
	require.NoError(t, db.Model(&f.cfg).UpdateColumn("status", "starting").Error)
	require.NotEmpty(t, f.plan().Routes[0].Blocked, "人工预览仍需等待接收器就绪")
	// 模拟接收器启动时读到完整私聊合集，重放同一批更新也只转存和发布一次。
	updates := []fileUpdate{f.privateMessage(46, 700, "/new 海岛日记 #旅行 #摄影")}
	for i, item := range f.items {
		u := f.privateMessage(int64(47+i), 700, "")
		media := fileMedia{ID: item.FileID, Size: 100}
		if item.Kind == "photo" {
			u.Message.Photo = []fileMedia{media}
		} else {
			u.Message.Video = &media
		}
		updates = append(updates, u)
	}
	updates = append(updates, f.privateMessage(51, 700, "/done"))
	var batch []json.RawMessage
	for _, u := range updates {
		raw, err := json.Marshal(u)
		require.NoError(t, err)
		batch = append(batch, raw)
	}
	for range 2 {
		require.NoError(t, f.s.processFileBatch(ctx, f.bot, &f.cfg, mockToken, batch))
	}
	require.EqualValues(t, 52, f.cfg.Offset)
	require.Equal(t, 4, strings.Count(strings.Join(f.calls, "/"), "copyMessage"))
	for i, method := range f.calls {
		if method == "copyMessage" {
			require.Equal(t, f.warehouse.ChatID, f.payloads[i]["chat_id"])
		}
	}
	var tasks []model.TgPublishTask
	require.NoError(t, db.Find(&tasks).Error)
	require.Len(t, tasks, 1)
	require.True(t, tasks[0].Automatic)
	require.NotEqual(t, f.r.ID, tasks[0].ResourceID)
	require.Contains(t, tasks[0].Caption, "海岛日记")
	require.Equal(t, []string{"旅行", "摄影"}, tasks[0].Categories)
	require.Len(t, tasks[0].PhotoIDs, 2)
	require.Len(t, tasks[0].VideoIDs, 2)
	require.Equal(t, channel.ID, tasks[0].TargetID)
	for _, cfg := range []map[string]any{
		{"status": "starting"}, {"status": "error"}, {"status": "running", "lease_until": time.Now().UTC().Add(-time.Minute)},
	} {
		require.NoError(t, db.Model(&f.cfg).UpdateColumns(cfg).Error)
		queued := f.step(channel.ID)
		require.Equal(t, "queued", queued.Status)
		require.True(t, queued.NextAt.After(time.Now()))
		require.False(t, queued.PendingReceipt)
		require.Zero(t, queued.PostID)
		require.False(t, f.s.claimPublish(ctx, &queued))
	}
	require.NotContains(t, f.calls, "sendMediaGroup")
	require.NoError(t, db.Model(&f.cfg).UpdateColumn("lease_until", time.Now().UTC().Add(time.Hour)).Error)
	posted := f.step(channel.ID)
	require.Equal(t, "waiting", posted.Status)
	require.NoError(t, db.Model(&posted).UpdateColumn("wait_since", time.Now().UTC().Add(-time.Hour)).Error)
	require.NoError(t, db.Model(&f.cfg).UpdateColumn("status", "starting").Error)
	require.Equal(t, "queued", f.step(channel.ID).Status)
	require.NoError(t, db.Model(&f.cfg).UpdateColumn("status", "running").Error)
	resumed := f.step(channel.ID)
	require.Equal(t, "waiting", resumed.Status)
	require.Empty(t, resumed.LastError)
	require.NoError(t, f.s.recordPublishForward(ctx, f.bot, f.forward(-202, posted.PostID, 752)))
	require.Equal(t, 1, f.step(channel.ID).SentVideos)
	require.NoError(t, db.Model(&f.cfg).UpdateColumn("lease_until", nil).Error)
	pause := f.step(channel.ID)
	require.Equal(t, "queued", pause.Status)
	require.Equal(t, 1, pause.SentVideos)
	require.EqualValues(t, 752, pause.ReplyID)
	require.NoError(t, db.Model(&f.cfg).UpdateColumn("lease_until", time.Now().UTC().Add(time.Hour)).Error)
	require.Equal(t, "success", f.step(channel.ID).Status)
	require.Equal(t, 1, strings.Count(strings.Join(f.calls, "/"), "sendMediaGroup"))
	require.Equal(t, 2, strings.Count(strings.Join(f.calls, "/"), "sendVideo"))
}

func TestPublishReceiverLinkAndDisable(t *testing.T) {
	f := newPublisher(t)
	db := f.s.db
	group := f.target("-203", true)
	require.NoError(t, db.Model(&f.tpl).Updates(map[string]any{"mode": "link", "body": "{标题} {链接}"}).Error)
	_, err := createDefaultShare(db, f.cfg, f.r.ID)
	require.NoError(t, err)
	require.NoError(t, db.Model(&f.cfg).UpdateColumns(map[string]any{"enabled": false, "status": "stopped"}).Error)
	require.NoError(t, prepareNewPublish(db, f.r, f.cats, true, nil))
	var n int64
	require.NoError(t, db.Model(&model.TgPublishTask{}).Count(&n).Error)
	require.Zero(t, n)
	require.NoError(t, db.Model(&f.cfg).UpdateColumns(map[string]any{"enabled": true, "status": "starting"}).Error)
	require.NoError(t, prepareNewPublish(db, f.r, f.cats, true, nil))
	require.Equal(t, "queued", f.step(group.ID).Status)
	require.NoError(t, db.Model(&f.cfg).UpdateColumn("status", "running").Error)
	// Telegram 权限核验期间停用接收器，最后一次检查必须拦住发送。
	original := f.reply
	f.reply = func(method string, p map[string]any) (int, string) {
		if method == "getChat" {
			require.NoError(t, db.Model(&f.cfg).UpdateColumn("enabled", false).Error)
		}
		return original(method, p)
	}
	stopped := f.step(group.ID)
	require.Equal(t, "failed", stopped.Status)
	require.Equal(t, errPublishReceiver.Error(), stopped.LastError)
	require.False(t, stopped.PendingReceipt)
	require.NotContains(t, f.calls, "sendMediaGroup")
}

func TestPublishSchedulerRecoversPersistedTasks(t *testing.T) {
	f := newPublisher(t)
	db := f.s.db
	conn, err := db.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	group := f.target("-203", true)
	future := f.target("-204", true)
	require.NoError(t, db.Model(&f.tpl).Updates(map[string]any{"mode": "link", "body": "{标题} {链接}"}).Error)
	_, err = createDefaultShare(db, f.cfg, f.r.ID)
	require.NoError(t, err)
	require.NoError(t, db.Model(&f.cfg).UpdateColumn("status", "starting").Error)
	require.NoError(t, prepareNewPublish(db, f.r, f.cats, true, nil))
	task, later := f.task(group.ID), f.task(future.ID)
	require.NoError(t, db.Model(&later).UpdateColumn("next_at", time.Now().UTC().Add(time.Hour)).Error)

	// 每次重建服务，使用实际调度循环从数据库选择到期任务。
	runUntil := func(status, lastError string) {
		t.Helper()
		s, err := NewTgBotService(db)
		require.NoError(t, err)
		s.client.Transport = f.s.client.Transport
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			s.RunPublishTasks(ctx)
		}()
		defer func() { cancel(); <-done }()
		require.Eventually(t, func() bool {
			var n int64
			return db.Model(&model.TgPublishTask{}).Where("id = ? AND status = ? AND last_error = ?", task.ID, status, lastError).Count(&n).Error == nil && n == 1
		}, 5*time.Second, 20*time.Millisecond)
	}
	runUntil("queued", errPublishStarting.Error())
	require.NotContains(t, f.calls, "sendMediaGroup")
	require.NoError(t, db.Model(&f.cfg).UpdateColumn("status", "running").Error)
	require.NoError(t, db.Model(&task).UpdateColumn("next_at", time.Now().UTC().Add(-time.Second)).Error)
	runUntil("success", "")
	require.Equal(t, 1, strings.Count(strings.Join(f.calls, "/"), "sendMediaGroup"))
	require.EqualValues(t, 501, f.task(group.ID).PostID)
	require.Equal(t, "queued", f.task(future.ID).Status)
	require.Zero(t, f.task(future.ID).PostID)
}
