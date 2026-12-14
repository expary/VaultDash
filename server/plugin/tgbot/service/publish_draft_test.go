package service

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func TestPublishAllCategoriesAndPlainTitle(t *testing.T) {
	f := newPublisher(t)
	ctx, db := t.Context(), f.s.db
	group := f.target("-203", true)
	var rule model.TgPublishRule
	require.NoError(t, db.First(&rule).Error)
	in := request.TgPublishRuleReq{ID: rule.ID, TargetID: group.ID, BotRecordID: f.bot.ID, TemplateID: f.tpl.ID, Enabled: true, Automatic: true}
	require.ErrorIs(t, f.s.SaveTgPublishRule(ctx, 10, in), errPublishConfig)
	in.AllCategories = true
	in.CategoryIDs = f.cats
	require.NoError(t, f.s.SaveTgPublishRule(ctx, 10, in))
	require.NoError(t, db.First(&rule).Error)
	require.True(t, rule.AllCategories)
	require.Empty(t, rule.CategoryIDs)
	require.NoError(t, f.s.SaveTgPublishTemplate(ctx, 10, request.TgPublishTemplateReq{ID: f.tpl.ID, BotRecordID: f.bot.ID, Name: f.tpl.Name, Body: "{纯标题} / {分类}", Mode: "video", PhotoCount: 1, IntervalSeconds: 2}))
	require.NoError(t, db.Model(&f.r).Update("title", "山谷 #自然 #纪实 2026").Error)
	require.Empty(t, f.plan().Routes)
	require.NoError(t, f.s.SaveTgPublishCategory(ctx, 10, request.TgPublishCategoryReq{BotRecordID: f.bot.ID, Name: "自然"}))
	plan := f.plan()
	require.Len(t, plan.Routes, 1)
	require.Equal(t, []string{"自然"}, plan.Routes[0].Categories)
	require.Equal(t, "山谷 #纪实 2026 / 自然", plan.Routes[0].Caption)
	in.AllCategories = false
	require.NoError(t, f.s.SaveTgPublishRule(ctx, 10, in))
	require.Empty(t, f.plan().Routes)
}

func (f *publishFixture) publishDraft(title string) model.TgFileDraft {
	f.t.Helper()
	db := f.s.db
	require.NoError(f.t, db.Model(&f.r).Updates(map[string]any{"status": "draft", "title": title}).Error)
	d := model.TgFileDraft{OwnerID: 10, BotRecordID: f.bot.ID, WarehouseID: f.warehouse.ID, ResourceID: f.r.ID, SourceChatID: "700", UserID: "700", NoticeID: 100}
	require.NoError(f.t, db.Create(&d).Error)
	require.NoError(f.t, f.s.showDraft(f.t.Context(), mockToken, d, false))
	require.Contains(f.t, fmt.Sprint(f.payloads[len(f.payloads)-1]), "选择分类")
	return d
}

func (f *publishFixture) pressPublish(d model.TgFileDraft, user int, cmd string) {
	f.t.Helper()
	var u fileUpdate
	require.NoError(f.t, json.Unmarshal(fmt.Appendf(nil, `{"callback_query":{"id":"ok","data":"in:%s:%d","from":{"id":%d},"message":{"message_id":%d,"chat":{"type":"private","id":700}}}}`, cmd, d.ID, user, d.NoticeID), &u))
	f.intake(u)
}

func TestPublishDraftPicker(t *testing.T) {
	f := newPublisher(t)
	db := f.s.db
	g := f.target("-203", true)
	for i := 0; i < 7; i++ {
		require.NoError(t, f.s.SaveTgPublishCategory(t.Context(), 10, request.TgPublishCategoryReq{BotRecordID: f.bot.ID, Name: fmt.Sprintf("主题%d", i)}))
	}
	foreign := model.TgPublishCategory{OwnerID: 10, BotRecordID: f.bot.ID + 1, Name: "其他Bot"}
	require.NoError(t, db.Create(&foreign).Error)
	d := f.publishDraft("湖畔")
	f.pressPublish(d, 700, "cats.0")
	require.Contains(t, fmt.Sprint(f.payloads[len(f.payloads)-1]), "下一页")
	f.pressPublish(d, 700, "cats.1")
	require.Contains(t, fmt.Sprint(f.payloads[len(f.payloads)-1]), "主题6")
	require.NotContains(t, fmt.Sprint(f.payloads[len(f.payloads)-1]), "其他Bot")
	add := fmt.Sprintf("cats.0.add.%d", f.cats[1])
	stale := d
	stale.NoticeID++
	f.pressPublish(stale, 700, add)
	f.pressPublish(d, 900, add)
	f.pressPublish(d, 700, fmt.Sprintf("cats.1.add.%d", foreign.ID))
	f.pressPublish(d, 700, "cats.9999999999")
	require.NoError(t, db.First(&d).Error)
	require.False(t, d.PublishCategoriesSet)
	f.pressPublish(d, 700, add)
	f.pressPublish(d, 700, add)
	require.NoError(t, db.First(&d).Error)
	require.True(t, d.PublishCategoriesSet)
	require.Equal(t, []uint{f.cats[1]}, d.PublishCategoryIDs)
	f.pressPublish(d, 700, "preview")
	require.Contains(t, fmt.Sprint(f.payloads[len(f.payloads)-1]), "摄影")
	f.intake(f.privateMessage(19, 700, "/title 修改 #旅行"))
	f.intake(f.privateMessage(20, 700, "/done"))
	require.Contains(t, fmt.Sprint(f.payloads[len(f.payloads)-1]), "已加入 1 个目标")
	require.Equal(t, []string{"摄影"}, f.task(g.ID).Categories)
	require.Equal(t, []uint{f.cats[1]}, f.plan().Content.CategoryIDs)
	require.NotContains(t, f.calls, "sendMediaGroup")
}

func TestPublishDraftStoreAndClear(t *testing.T) {
	for _, action := range []string{"store", "clear", "drop"} {
		t.Run(action, func(t *testing.T) {
			f := newPublisher(t)
			f.target("-203", true)
			d := f.publishDraft("云海 #摄影")
			if action == "store" {
				f.pressPublish(d, 700, "store")
				require.Contains(t, fmt.Sprint(f.payloads[len(f.payloads)-1]), "已仅入库")
				require.Equal(t, []uint{f.cats[1]}, f.plan().Content.CategoryIDs)
			} else {
				cmd := "cats.0.clear"
				if action == "drop" {
					cmd = fmt.Sprintf("cats.0.drop.%d", f.cats[1])
				}
				f.pressPublish(d, 700, cmd)
				f.pressPublish(d, 700, "done")
				require.Empty(t, f.plan().Content.CategoryIDs)
			}
			var n int64
			require.NoError(t, f.s.db.Model(&model.TgPublishTask{}).Count(&n).Error)
			require.Zero(t, n)
			require.NoError(t, f.s.db.Model(&model.TgShare{}).Count(&n).Error)
			require.EqualValues(t, 1, n)
		})
	}
}
