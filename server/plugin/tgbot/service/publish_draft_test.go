package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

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

func (f *fileFixture) pressPublish(d model.TgFileDraft, user int, cmd string) {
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

func TestPublishDraftPhotoOnlyToSelectedTargets(t *testing.T) {
	f := newPublisher(t)
	db := f.s.db
	channel := f.target("-201", true)
	manual := f.target("-203", false)
	f.target("-204", true)
	require.NoError(t, db.Model(&f.tpl).Updates(map[string]any{"mode": "media", "photo_count": 2}).Error)
	require.NoError(t, db.Where("resource_id = ? AND kind = ?", f.r.ID, "video").Delete(&model.TgResourceItem{}).Error)
	d := f.publishDraft("图文合集")
	last := func() string { return fmt.Sprint(f.payloads[len(f.payloads)-1]) }
	require.Contains(t, last(), "主帖图片")
	require.Contains(t, last(), "主帖文案")
	require.Contains(t, last(), "发布目标")
	f.pressPublish(d, 700, "photos")
	require.Contains(t, last(), "前几张图片")
	f.pressPublish(d, 700, "photos.1")
	require.Contains(t, last(), "主图 · 图片")
	require.Contains(t, last(), "内容 · 图片")
	f.pressPublish(d, 700, "caption")
	require.Contains(t, last(), "/caption")
	f.intake(f.privateMessage(122, 700, "/caption 自定义 <海边>\n第二行"))
	require.Contains(t, last(), "自定义 &lt;海边&gt;")
	f.pressPublish(d, 700, "to.0")
	require.Contains(t, last(), "后台确认")
	require.Contains(t, last(), "立即发布")
	for _, id := range []uint{channel.ID, channel.ID, manual.ID} {
		f.pressPublish(d, 700, fmt.Sprintf("to.0.add.%d", id))
	}
	f.intake(f.privateMessage(123, 700, "/preview"))
	require.Contains(t, last(), "已指定 2 个目标")
	require.Contains(t, last(), channel.Title)
	require.Contains(t, last(), manual.Title)
	require.NotContains(t, last(), "目的地-204")
	f.intake(f.privateMessage(124, 700, "/done"))
	require.Contains(t, last(), "已加入 1 个目标")
	require.Contains(t, last(), "其余目标")
	var tasks []model.TgPublishTask
	require.NoError(t, db.Find(&tasks).Error)
	require.Len(t, tasks, 1)
	require.Equal(t, channel.ID, tasks[0].TargetID)
	require.Equal(t, "自定义 <海边>\n第二行", tasks[0].Caption)
	require.Equal(t, []uint{f.items[0].ID}, tasks[0].PhotoIDs)
	require.Equal(t, []uint{f.items[1].ID}, tasks[0].ReplyPhotoIDs)
	require.Empty(t, tasks[0].VideoIDs)
	require.True(t, tasks[0].Automatic)
	var selection model.TgPublishSelection
	require.NoError(t, db.Where("resource_id = ?", f.r.ID).Take(&selection).Error)
	require.True(t, selection.Direct)
	require.ElementsMatch(t, []uint{channel.ID, manual.ID}, selection.TargetIDs)
	require.Equal(t, tasks[0].Caption, selection.Caption)
	require.Equal(t, tasks[0].ReplyPhotoIDs, selection.ReplyPhotoIDs)
	require.NotContains(t, f.calls, "copyMessage")
	require.NotContains(t, f.calls, "sendPhoto")
}

func TestPublishDraftTargetResetClearAndStore(t *testing.T) {
	for _, action := range []string{"store", "to.0.clear", "drop", "to.0.reset"} {
		t.Run(action, func(t *testing.T) {
			f := newPublisher(t)
			target := f.target("-201", true)
			d := f.publishDraft("旅程 #旅行")
			f.pressPublish(d, 700, fmt.Sprintf("to.0.add.%d", target.ID))
			if action == "store" {
				f.pressPublish(d, 700, action)
			} else {
				if action == "drop" {
					f.pressPublish(d, 700, fmt.Sprintf("to.0.drop.%d", target.ID))
				} else {
					f.pressPublish(d, 700, action)
				}
				f.pressPublish(d, 700, "done")
			}
			var count int64
			require.NoError(t, f.s.db.Model(&model.TgPublishTask{}).Count(&count).Error)
			if action == "to.0.reset" {
				require.EqualValues(t, 1, count)
			} else {
				require.Zero(t, count)
			}
			if action == "store" {
				require.Equal(t, []uint{target.ID}, f.plan().Content.TargetIDs)
			}
		})
	}
}

func TestPublishDraftPrivateAccess(t *testing.T) {
	f := newPublisher(t)
	db := f.s.db
	d := f.publishDraft("相册")
	last := func() string { return fmt.Sprint(f.payloads[len(f.payloads)-1]) }
	require.Contains(t, last(), noDraftTargets)
	g := f.target("-201", true)
	for i := 0; i < 8; i++ {
		require.NoError(t, db.Create(&model.TgPublishTarget{OwnerID: 10, BotRecordID: f.bot.ID, Enabled: true, ChatID: fmt.Sprintf("-6%d", i), Title: fmt.Sprintf("频道%d", i)}).Error)
	}
	foreign := model.TgPublishTarget{OwnerID: 11, BotRecordID: f.bot.ID, Enabled: true, Title: "其他账号", ChatID: "-2000"}
	require.NoError(t, db.Create(&foreign).Error)
	f.pressPublish(d, 700, "to.1")
	require.Contains(t, last(), "频道7")
	require.NotContains(t, last(), foreign.Title)
	f.pressPublish(d, 700, fmt.Sprintf("to.1.add.%d", foreign.ID))
	f.pressPublish(d, 700, "to.0.add.99999")
	var invalid model.TgFileDraft
	require.NoError(t, db.First(&invalid).Error)
	require.True(t, invalid.PublishTargetsSet)
	require.Empty(t, invalid.PublishTargetIDs)
	f.pressPublish(d, 700, "to.0.reset")
	f.pressPublish(d, 700, "photos.11")
	stale := d
	stale.NoticeID++
	f.pressPublish(stale, 700, fmt.Sprintf("to.0.add.%d", g.ID))
	f.pressPublish(d, 900, fmt.Sprintf("to.0.add.%d", g.ID))
	f.intake(f.privateMessage(200, 700, "/caption "+mockToken))
	f.intake(f.privateMessage(201, 700, "/caption "+strings.Repeat("🌅", 513)))
	require.NoError(t, db.First(&d).Error)
	require.Empty(t, d.PublishCaption)
	require.Zero(t, d.PublishMainPhotoCount)
	require.False(t, d.PublishTargetsSet)
	f.intake(f.privateMessage(202, 700, "/caption 临时文案"))
	f.pressPublish(d, 700, "caption.clear")
	require.NoError(t, db.First(&d).Error)
	require.Empty(t, d.PublishCaption)
	require.NoError(t, db.Model(&d).Update("source_chat_id", "-123").Error)
	f.intake(f.message(203, "/preview"))
	require.NotContains(t, last(), g.Title)
	require.NotContains(t, last(), "发布目标")
	var u fileUpdate
	require.NoError(t, json.Unmarshal(fmt.Appendf(nil, `{"callback_query":{"id":"ok","data":"in:to.0.add.%d:%d","from":{"id":700},"message":{"message_id":100,"chat":{"type":"supergroup","id":-123}}}}`, g.ID, d.ID), &u))
	f.intake(u)
	require.NoError(t, db.First(&d).Error)
	require.False(t, d.PublishTargetsSet)
}

func TestPublishDraftDisabledTargetCannotFallBackToCategory(t *testing.T) {
	f := newPublisher(t)
	f.target("-203", true)
	other := f.target("-201", true)
	d := f.publishDraft("相册 #旅行")
	f.pressPublish(d, 700, "to.0")
	require.NoError(t, f.s.db.Model(&other).Update("enabled", false).Error)
	f.pressPublish(d, 700, fmt.Sprintf("to.0.add.%d", other.ID))
	f.pressPublish(d, 700, "done")
	var count int64
	require.NoError(t, f.s.db.Model(&model.TgPublishTask{}).Count(&count).Error)
	require.Zero(t, count)
	require.Empty(t, f.plan().Content.TargetIDs)
}

func TestPrivateDraftWithoutRulesOrCategories(t *testing.T) {
	f := newFileFixture(t)
	db := f.s.db
	until := time.Now().UTC().Add(time.Hour)
	f.cfg.Lease, f.cfg.LeaseUntil = "receiver", &until
	require.NoError(t, db.Create(&f.cfg).Error)
	target := model.TgPublishTarget{OwnerID: 10, BotRecordID: f.bot.ID, Enabled: true, Type: "channel", ChatID: "-201", Title: "测试频道", DiscussionID: "-202"}
	require.NoError(t, db.Create(&target).Error)
	f.intake(f.privateMessage(1, 700, "/new 测试图集"))
	var d model.TgFileDraft
	require.NoError(t, db.First(&d).Error)
	f.pressPublish(d, 700, "photos.1")
	f.pressPublish(d, 700, fmt.Sprintf("to.0.add.%d", target.ID))
	f.intake(f.privateMessage(2, 700, "/caption 今天的图集"))
	for i := 0; i < 3; i++ {
		u := f.privateMessage(int64(3+i), 700, "")
		u.Message.Document = &fileMedia{ID: fmt.Sprintf("ref%d", i), Name: fmt.Sprintf("风景%d.png", i), Size: 150}
		f.intake(u)
	}
	f.intake(f.privateMessage(6, 700, "/preview"))
	summary := fmt.Sprint(f.payloads[len(f.payloads)-1])
	require.Contains(t, summary, "主图 · 风景0.png")
	require.Contains(t, summary, "内容 · 风景2.png")
	require.Contains(t, summary, "测试频道（后台确认）")
	f.intake(f.privateMessage(7, 700, "/done"))
	require.Contains(t, fmt.Sprint(f.payloads[len(f.payloads)-1]), "未自动发布")
	var jobs int64
	require.NoError(t, db.Model(&model.TgPublishTask{}).Count(&jobs).Error)
	require.Zero(t, jobs)
	preview, err := f.s.PreviewTgPublish(t.Context(), 10, request.TgPublishPreviewReq{ResourceID: d.ResourceID})
	require.NoError(t, err)
	require.True(t, preview.Content.Direct)
	require.Equal(t, []uint{target.ID}, preview.Content.TargetIDs)
	require.Len(t, preview.Content.PhotoIDs, 1)
	require.Len(t, preview.Content.ReplyPhotoIDs, 2)
	require.Equal(t, "今天的图集", preview.Content.Caption)
}
