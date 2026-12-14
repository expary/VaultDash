package service

import (
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/stretchr/testify/require"
)

func TestPublishScheduleWindow(t *testing.T) {
	day := time.Date(2026, 12, 31, 0, 0, 0, 0, publishBeijing).UTC()
	task := model.TgPublishTask{Automatic: true, ScheduledAt: day.Add(9 * time.Hour),
		Schedule: []model.TgPublishSlot{{Time: "09:00", Count: 2}, {Time: "19:30", Count: 1}},
	}
	evening := day.Add(19*time.Hour + 30*time.Minute)
	require.False(t, missedPublishSlot(task, evening.Add(-time.Second)))
	require.True(t, missedPublishSlot(task, evening))
	task.ScheduledAt = evening
	midnight := day.Add(24 * time.Hour)
	require.False(t, missedPublishSlot(task, midnight.Add(-time.Second)))
	require.True(t, missedPublishSlot(task, midnight))
	task.Automatic = false
	require.False(t, missedPublishSlot(task, midnight))
	task.Automatic, task.Schedule = true, nil
	require.False(t, missedPublishSlot(task, midnight))
}

func TestPublishScheduleMissedPostsKeepReservationsAndOrder(t *testing.T) {
	f := newPublisher(t)
	ctx, db := t.Context(), f.s.db
	g := f.target("-203", true)
	f.setSchedule(g.ID, model.TgPublishSlot{Time: "00:00", Count: 1})
	// 明天已有一份预约，另两份模拟跨天积压。先入库的任务计划更晚。
	f.newScheduledResource(nil)
	reserved := f.task(g.ID)
	day := publishMidnight(time.Now())
	makeDue := func(days int) model.TgPublishTask {
		t.Helper()
		f.newScheduledResource(nil)
		task := f.task(g.ID)
		require.Equal(t, []model.TgPublishSlot{{Time: "00:00", Count: 1}}, task.Schedule)
		when := day.AddDate(0, 0, days)
		require.NoError(t, db.Model(&task).UpdateColumns(map[string]any{"scheduled_at": when, "next_at": when}).Error)
		return task
	}
	later := makeDue(-1)
	earlier := makeDue(-2)
	f.setSchedule(g.ID, model.TgPublishSlot{Time: "12:00", Count: 20}) // 存量任务仍按原计划
	now := time.Now().UTC()
	firstExpected := nextPublishSlot(earlier.Schedule, now, []time.Time{reserved.ScheduledAt})
	secondExpected := nextPublishSlot(later.Schedule, firstExpected, []time.Time{reserved.ScheduledAt, firstExpected})
	var ids []uint
	require.NoError(t, db.Model(&model.TgPublishTask{}).Where("id IN (?)", publishHeads(db, now)).Pluck("id", &ids).Error)
	require.Equal(t, []uint{earlier.ID}, ids)
	require.False(t, f.s.claimPublish(ctx, &later))
	for i, task := range []model.TgPublishTask{earlier, later} {
		require.False(t, f.s.claimPublish(ctx, &task))
		var updated model.TgPublishTask
		require.NoError(t, db.First(&updated, task.ID).Error)
		want := firstExpected
		if i == 1 {
			want = secondExpected
		}
		require.Equal(t, want.UTC(), updated.ScheduledAt.UTC())
		require.Equal(t, updated.ScheduledAt, updated.NextAt)
		require.Equal(t, "queued", updated.Status)
		require.Greater(t, updated.Version, task.Version)
		require.False(t, f.s.claimPublish(ctx, &updated))
	}
	require.NotContains(t, f.calls, "sendMediaGroup")
}

func TestPublishScheduleOverdueReceiptsAndReplies(t *testing.T) {
	f := newPublisher(t)
	ctx, db := t.Context(), f.s.db
	g := f.target("-203", true)
	f.setSchedule(g.ID, model.TgPublishSlot{Time: "00:00", Count: 1})
	f.newScheduledResource(nil)
	task := f.task(g.ID)
	yesterday := publishMidnight(time.Now()).AddDate(0, 0, -1)
	require.NoError(t, db.Model(&task).UpdateColumns(map[string]any{
		"scheduled_at": yesterday, "next_at": yesterday, "status": "sending", "lease": "stale", "pending_receipt": true,
	}).Error)
	require.True(t, f.s.claimPublish(ctx, &task))
	f.s.processPublish(ctx, task)
	pending := f.task(g.ID)
	require.Equal(t, "uncertain", pending.Status)
	require.Equal(t, yesterday, pending.ScheduledAt.UTC())
	require.False(t, f.s.claimPublish(ctx, &pending))
	require.NotContains(t, f.calls, "sendMediaGroup")
	require.NoError(t, db.Model(&pending).UpdateColumns(map[string]any{
		"post_id": 501, "reply_id": 501, "pending_receipt": false, "status": "queued",
	}).Error)
	require.Equal(t, 1, f.step(g.ID).SentVideos)
	done := f.step(g.ID)
	require.Equal(t, "success", done.Status)
	require.Equal(t, yesterday, done.ScheduledAt.UTC())
	require.Equal(t, 2, done.SentVideos)
	require.NotContains(t, f.calls, "sendMediaGroup")
}

func TestPublishUncertainTaskBlocksLaterTargetPosts(t *testing.T) {
	f := newPublisher(t)
	g := f.target("-203", true)
	f.setSchedule(g.ID, model.TgPublishSlot{Time: "00:00", Count: 4})
	f.newScheduledResource(nil)
	first := f.task(g.ID)
	f.newScheduledResource(nil)
	second := f.task(g.ID)
	now := time.Now().UTC()
	require.NoError(t, f.s.db.Model(&first).UpdateColumns(map[string]any{
		"status": "uncertain", "pending_receipt": true, "last_error": "人工核对", "next_at": now,
	}).Error)
	require.NoError(t, f.s.db.Model(&second).UpdateColumn("next_at", now.Add(-time.Second)).Error)
	require.False(t, f.s.claimPublish(t.Context(), &first), "扫描后变为待核实的任务不能领取")
	require.False(t, f.s.claimPublish(t.Context(), &second), "人工待核实任务须先处理，不能自动发布后续主帖")
	var stillPending model.TgPublishTask
	require.NoError(t, f.s.db.First(&stillPending, first.ID).Error)
	require.Equal(t, "uncertain", stillPending.Status)
	require.Zero(t, stillPending.PostID)
	require.Equal(t, "queued", f.task(g.ID).Status)
	require.NotContains(t, f.calls, "sendMediaGroup")
}

func TestPublishFailedReplyAllowsLaterTargetPosts(t *testing.T) {
	f := newPublisher(t)
	g := f.target("-203", true)
	f.setSchedule(g.ID, model.TgPublishSlot{Time: "00:00", Count: 4})
	f.newScheduledResource(nil)
	first := f.task(g.ID)
	f.newScheduledResource(nil)
	second := f.task(g.ID)
	now := time.Now().UTC()
	require.NoError(t, f.s.db.Model(&first).UpdateColumns(map[string]any{
		"status": "failed", "post_id": 501, "reply_id": 501, "last_error": "视频发送失败", "next_at": now,
	}).Error)
	require.NoError(t, f.s.db.Model(&second).UpdateColumn("next_at", now.Add(-time.Second)).Error)
	require.True(t, f.s.claimPublish(t.Context(), &second), "明确失败的任务保留重试入口，不阻塞目标后续发布")
	var failed model.TgPublishTask
	require.NoError(t, f.s.db.First(&failed, first.ID).Error)
	require.Equal(t, "failed", failed.Status)
	require.EqualValues(t, 501, failed.PostID)
	require.Zero(t, f.task(g.ID).PostID)
	require.NotContains(t, f.calls, "sendMediaGroup")
}
