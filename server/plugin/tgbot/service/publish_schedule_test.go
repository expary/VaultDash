package service

import (
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func (f *publishFixture) setSchedule(target uint, slots ...model.TgPublishSlot) {
	f.t.Helper()
	var rule model.TgPublishRule
	require.NoError(f.t, f.s.db.Where("target_id = ?", target).Take(&rule).Error)
	require.NoError(f.t, f.s.SaveTgPublishRule(f.t.Context(), 10, request.TgPublishRuleReq{
		ID: rule.ID, BotRecordID: f.bot.ID, TargetID: target, TemplateID: f.tpl.ID,
		CategoryIDs: f.cats, Enabled: true, Automatic: true, Schedule: slots,
	}))
}

func (f *publishFixture) newScheduledResource(at *time.Time) {
	f.t.Helper()
	require.NoError(f.t, fileTransaction(f.s.db, func(tx *gorm.DB) error {
		r := f.r
		r.ID = 0
		if err := tx.Create(&r).Error; err != nil {
			return err
		}
		for _, item := range f.items {
			item.ID, item.ResourceID = 0, r.ID
			item.SourceMessageID += int64(r.ID) * 10
			if err := tx.Create(&item).Error; err != nil {
				return err
			}
		}
		return prepareNewPublish(tx, r, f.cats, true, at)
	}))
}

func TestPublishScheduleIndependentTargets(t *testing.T) {
	f := newPublisher(t)
	group, channel := f.target("-203", true), f.target("-201", true)
	immediate := f.target("-204", true)
	f.setSchedule(group.ID, model.TgPublishSlot{Time: "20:00", Count: 1}, model.TgPublishSlot{Time: "09:00", Count: 2})
	f.setSchedule(channel.ID, model.TgPublishSlot{Time: "10:00", Count: 1})
	// 北京时间 12 月 31 日 09:00。手动同一秒发帖也不占自动名额。
	at := time.Date(2099, 12, 31, 1, 0, 0, 0, time.UTC)
	manual := f.submit(group.ID)
	manual.ScheduledAt = &at
	require.NoError(t, f.s.SubmitTgPublish(t.Context(), 10, manual))
	for i, delay := range []time.Duration{0, 0, 11 * time.Hour, 24 * time.Hour} {
		f.newScheduledResource(&at)
		for id, want := range map[uint]time.Time{
			group.ID: at.Add(delay), channel.ID: at.Add(time.Hour).AddDate(0, 0, i), immediate.ID: at,
		} {
			task := f.task(id)
			require.True(t, task.Automatic)
			require.Equal(t, want, task.ScheduledAt.UTC())
			require.True(t, want.Equal(task.NextAt))
			require.Len(t, task.PhotoIDs, 2)
			require.Len(t, task.VideoIDs, 2)
			require.False(t, f.s.claimPublish(t.Context(), &task))
		}
	}
	// 后续上传的脚本只限制自己的最早时间，未占用的更早时点仍可分配。
	later := at.AddDate(0, 0, 4).Add(time.Second)
	f.newScheduledResource(&later)
	require.Equal(t, at.AddDate(0, 0, 4).Add(11*time.Hour), f.task(group.ID).ScheduledAt.UTC())
	f.newScheduledResource(&at)
	require.Equal(t, at.AddDate(0, 0, 1), f.task(group.ID).ScheduledAt.UTC())
}

func TestPublishScheduleCancelAndRetry(t *testing.T) {
	f := newPublisher(t)
	g := f.target("-203", true)
	f.setSchedule(g.ID, model.TgPublishSlot{Time: "00:00", Count: 1})
	at := time.Date(2099, 10, 20, 15, 59, 59, 0, time.UTC)
	midnight := at.Add(time.Second)
	f.newScheduledResource(&at)
	task := f.task(g.ID)
	require.Equal(t, midnight, task.ScheduledAt.UTC())
	require.NoError(t, f.s.UpdateTgPublishTask(t.Context(), 10, request.TgPublishAction{ID: task.ID, Version: task.Version, Action: "cancel"}))
	f.newScheduledResource(&at)
	task = f.task(g.ID)
	require.Equal(t, midnight, task.ScheduledAt.UTC())
	require.NoError(t, f.s.db.Model(&task).UpdateColumn("next_at", midnight.Add(time.Hour)).Error)
	f.newScheduledResource(&at)
	require.Equal(t, midnight.AddDate(0, 0, 1), f.task(g.ID).ScheduledAt.UTC())
}

func TestPublishScheduleDraft(t *testing.T) {
	f := newPublisher(t)
	g := f.target("-203", true)
	f.setSchedule(g.ID, model.TgPublishSlot{Time: "00:10", Count: 1})
	f.publishDraft("夜游 #摄影")
	before := time.Now().UTC()
	f.intake(f.privateMessage(21, 700, "/done"))
	task := f.task(g.ID)
	require.True(t, task.ScheduledAt.After(before))
	require.True(t, task.ScheduledAt.Before(time.Now().AddDate(0, 0, 1)))
	require.Equal(t, "16:10", task.ScheduledAt.UTC().Format("15:04"))
	require.Equal(t, task.NextAt, task.ScheduledAt)
	require.False(t, f.s.claimPublish(t.Context(), &task))
	require.NotContains(t, f.calls, "sendMediaGroup")
}
