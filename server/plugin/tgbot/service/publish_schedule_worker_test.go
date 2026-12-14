package service

import (
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/stretchr/testify/require"
)

func TestPublishScheduleFinishesCommentsBeforeNextPost(t *testing.T) {
	f := newPublisher(t)
	ctx, db := t.Context(), f.s.db
	channel := f.target("-201", true)
	f.setSchedule(channel.ID, model.TgPublishSlot{Time: "00:00", Count: 2})
	require.NoError(t, prepareNewPublish(db, f.r, f.cats, true, nil))
	first := f.task(channel.ID)
	r := f.r
	r.ID, r.Title = 0, "第二份合集"
	require.NoError(t, db.Create(&r).Error)
	for _, item := range f.items {
		item.ID, item.ResourceID = 0, r.ID
		item.SourceMessageID += 10
		item.FileID += "_second"
		require.NoError(t, db.Create(&item).Error)
	}
	require.NoError(t, prepareNewPublish(db, r, f.cats, true, nil))
	second := f.task(channel.ID)
	require.NotEqual(t, first.ID, second.ID)
	require.Equal(t, first.ScheduledAt, second.ScheduledAt)
	f.newScheduledResource(nil)
	third := f.task(channel.ID)
	require.Equal(t, second.ScheduledAt.AddDate(0, 0, 1), third.ScheduledAt)
	// 模拟首批到期，跳过发送间隔，核对等待转发和评论的顺序。
	due := publishMidnight(time.Now())
	require.NoError(t, db.Model(&model.TgPublishTask{}).Where("id IN ?", []uint{first.ID, second.ID}).
		UpdateColumns(map[string]any{"scheduled_at": due, "next_at": due}).Error)
	step := func(task *model.TgPublishTask) {
		t.Helper()
		require.NoError(t, db.Model(task).UpdateColumn("next_at", due).Error)
		require.True(t, f.s.claimPublish(ctx, task))
		f.s.processPublish(ctx, *task)
		require.NoError(t, db.First(task, task.ID).Error)
		require.NoError(t, db.Model(&channel).UpdateColumn("available_at", nil).Error)
	}
	step(&first)
	require.Equal(t, "waiting", first.Status)
	step(&first) // 首次查询尚无转发，下次轮询在未来。
	require.True(t, first.NextAt.After(time.Now()))
	require.False(t, f.s.claimPublish(ctx, &second), "等待讨论组转发时不得插入下一帖")
	require.NoError(t, f.s.recordPublishForward(ctx, f.bot, f.forward(-202, first.PostID, 752)))
	step(&first)
	require.Equal(t, 1, first.SentVideos)
	require.False(t, f.s.claimPublish(ctx, &second), "两条评论之间不得插入下一帖")
	step(&first)
	require.Equal(t, "success", first.Status)
	require.Equal(t, 2, first.SentVideos)
	f.send = func(method string, _ map[string]any) (int, string) {
		if method == "sendMediaGroup" {
			return 200, `{"ok":true,"result":[{"message_id":503,"chat":{"id":-201}},{"message_id":504,"chat":{"id":-201}}]}`
		}
		return 0, ""
	}
	step(&second)
	require.Equal(t, "waiting", second.Status)
	require.NoError(t, f.s.recordPublishForward(ctx, f.bot, f.forward(-202, second.PostID, 753)))
	step(&second)
	step(&second)
	require.Equal(t, "success", second.Status)
	require.Equal(t, 2, second.SentVideos)
	require.False(t, f.s.claimPublish(ctx, &third))
	require.Equal(t, third.ScheduledAt, f.task(channel.ID).ScheduledAt)
	var sent []string
	var replies []int64
	for i, method := range f.calls {
		p := f.payloads[i]
		switch method {
		case "sendMediaGroup":
			require.Equal(t, channel.ChatID, p["chat_id"])
			require.Len(t, p["media"], 2)
			photo := p["media"].([]any)[0].(map[string]any)
			require.NotEmpty(t, photo["caption"])
			sent = append(sent, photo["media"].(string))
		case "sendVideo":
			require.Equal(t, channel.DiscussionID, p["chat_id"])
			reply := p["reply_parameters"].(map[string]any)
			replies = append(replies, int64(reply["message_id"].(float64)))
			sent = append(sent, p["video"].(string))
		}
	}
	require.Equal(t, []string{
		"ref_photo_0", "ref_video_2", "ref_video_3",
		"ref_photo_0_second", "ref_video_2_second", "ref_video_3_second",
	}, sent)
	require.Equal(t, []int64{752, 752, 753, 753}, replies)
	var n int64
	require.NoError(t, db.Model(&model.TgPublishTask{}).Where("target_id = ? AND scheduled_at = ?", channel.ID, due).Count(&n).Error)
	require.EqualValues(t, 2, n)
}
