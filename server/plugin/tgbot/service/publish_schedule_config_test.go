package service

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func TestPublishScheduleRuleRoundTrip(t *testing.T) {
	f := newPublisher(t)
	ctx := t.Context()
	target := model.TgPublishTarget{OwnerID: 10, BotRecordID: f.bot.ID, ChatID: "-203", Enabled: true}
	require.NoError(t, f.s.db.Create(&target).Error)
	in := request.TgPublishRuleReq{BotRecordID: f.bot.ID, TargetID: target.ID, TemplateID: f.tpl.ID, AllCategories: true, Enabled: true}
	require.NoError(t, json.Unmarshal([]byte(`{"automatic":true,"schedule":[{"time":"23:59","count":1000},{"time":"00:00","count":1}]}`), &in))
	require.NoError(t, f.s.SaveTgPublishRule(ctx, 10, in))
	read := func() model.TgPublishRule {
		t.Helper()
		q := request.TgFileSearch{BotRecordID: f.bot.ID}
		q.Page, q.PageSize = 1, 10
		rows, total, err := f.s.GetTgPublishRuleList(ctx, 10, q)
		require.NoError(t, err)
		require.EqualValues(t, 1, total)
		require.Len(t, rows, 1)
		return rows[0].TgPublishRule
	}
	saved := read()
	require.True(t, saved.Automatic)
	require.Equal(t, []model.TgPublishSlot{{Time: "00:00", Count: 1}, {Time: "23:59", Count: 1000}}, saved.Schedule)
	data, err := json.Marshal(saved)
	require.NoError(t, err)
	require.Contains(t, string(data), `"schedule":[{"time":"00:00","count":1},{"time":"23:59","count":1000}]`)

	in.ID = saved.ID
	in.Schedule = []model.TgPublishSlot{{Time: "09:00", Count: 2}}
	require.Error(t, f.s.SaveTgPublishRule(ctx, 11, in))
	require.Equal(t, saved.Schedule, read().Schedule)
	require.NoError(t, f.s.SaveTgPublishRule(ctx, 10, in))
	require.Equal(t, in.Schedule, read().Schedule)
	invalid := in
	invalid.Schedule = append(invalid.Schedule, model.TgPublishSlot{Time: "09:00", Count: 3})
	require.ErrorContains(t, f.s.SaveTgPublishRule(ctx, 10, invalid), "重复")
	require.Equal(t, in.Schedule, read().Schedule)

	in.Automatic = false
	require.NoError(t, f.s.SaveTgPublishRule(ctx, 10, in))
	manual := read()
	require.False(t, manual.Automatic)
	require.Equal(t, []model.TgPublishSlot{}, manual.Schedule)
	in.Automatic, in.Schedule = true, nil
	require.NoError(t, f.s.SaveTgPublishRule(ctx, 10, in))
	immediate := read()
	require.True(t, immediate.Automatic)
	require.Equal(t, []model.TgPublishSlot{}, immediate.Schedule)
}

func TestPublishScheduleRuleValidation(t *testing.T) {
	for _, clock := range []string{"", "9:00", "0900", "09:0", "09:00:00", "24:00", "12:60", " 9:00", "09:00 "} {
		_, err := normalizePublishSchedule([]model.TgPublishSlot{{Time: clock, Count: 1}})
		require.ErrorContains(t, err, "HH:mm", clock)
	}
	for _, count := range []int{-1, 0, 1001} {
		_, err := normalizePublishSchedule([]model.TgPublishSlot{{Time: "09:00", Count: count}})
		require.ErrorContains(t, err, "主帖数")
	}
	slots := make([]model.TgPublishSlot, 24)
	for i := range slots {
		slots[i] = model.TgPublishSlot{Time: fmt.Sprintf("%02d:00", i), Count: 2}
	}
	_, err := normalizePublishSchedule(slots)
	require.NoError(t, err)
	_, err = normalizePublishSchedule(append(slots, model.TgPublishSlot{Time: "23:01", Count: 2}))
	require.ErrorContains(t, err, "24")
}
