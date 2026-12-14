package service

import (
	"fmt"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func TestPublishDirectCompositionAndTargets(t *testing.T) {
	f := newPublisher(t)
	ctx, db := t.Context(), f.s.db
	c, d, g := f.target("-201", false), f.target("-202", false), f.target("-203", false)
	content := request.TgPublishContent{Title: "相册", Direct: true, Caption: "晚霞 {标题}", PhotoIDs: []uint{f.items[1].ID}, ReplyPhotoIDs: []uint{f.items[0].ID}, TargetIDs: []uint{c.ID}}
	req := request.TgPublishPreviewReq{ResourceID: f.r.ID, Content: &content}
	preview, err := f.s.PreviewTgPublish(ctx, 10, req)
	require.NoError(t, err)
	require.Len(t, preview.Routes, 3)
	require.Equal(t, content.Caption, preview.Routes[0].Caption)
	require.True(t, preview.Routes[0].Protect)
	require.NoError(t, f.s.SaveTgPublishSelection(ctx, 10, request.TgPublishSaveReq{ResourceID: f.r.ID, Version: preview.Version, Content: &preview.Content}))
	saved := f.plan().Content
	require.Equal(t, preview.Content, saved)
	require.Error(t, f.s.SubmitTgPublish(ctx, 10, f.submit(g.ID)))
	for _, ids := range [][]uint{{f.items[1].ID}, {f.items[2].ID}, {f.items[0].ID, f.items[0].ID}, {999999}} {
		content.ReplyPhotoIDs = ids
		_, err = f.s.PreviewTgPublish(ctx, 10, req)
		require.Error(t, err)
	}
	content = saved
	content.TargetIDs = []uint{c.ID, d.ID}
	preview, err = f.s.PreviewTgPublish(ctx, 10, req)
	require.NoError(t, err)
	require.Error(t, f.s.SubmitTgPublish(ctx, 10, request.TgPublishSubmitReq{TgPublishSaveReq: request.TgPublishSaveReq{ResourceID: f.r.ID, Version: preview.Version, Content: &preview.Content}, TargetIDs: content.TargetIDs}))
	stale := f.submit(c.ID)
	require.NoError(t, db.Model(&c).Update("enabled", false).Error)
	require.Error(t, f.s.SubmitTgPublish(ctx, 10, stale))
	require.Empty(t, f.plan().Content.TargetIDs)
	require.Error(t, f.s.SubmitTgPublish(ctx, 10, f.submit(g.ID)), "直发不能自动选中剩余目标")
	var n int64
	require.NoError(t, db.Model(&model.TgPublishTask{}).Count(&n).Error)
	require.Zero(t, n)
}

func TestPublishMissingCategoryPreservesManualSelection(t *testing.T) {
	f := newPublisher(t)
	target := f.target("-203", true)
	options := publishUploadOptions{Caption: "海景", MainPhotoCount: 1, TargetIDs: []uint{target.ID}}
	require.NoError(t, prepareUploadPublish(f.s.db, f.r, []uint{f.cats[0], 9999}, true, nil, options))
	p := f.plan()
	require.True(t, p.Content.Direct)
	require.Equal(t, options.Caption, p.Content.Caption)
	require.Equal(t, options.TargetIDs, p.Content.TargetIDs)
	require.Equal(t, []uint{f.cats[0]}, p.Content.CategoryIDs)
	require.Len(t, p.Content.PhotoIDs, 1)
	require.Len(t, p.Content.ReplyPhotoIDs, 1)
	var count int64
	require.NoError(t, f.s.db.Model(&model.TgPublishTask{}).Count(&count).Error)
	require.Zero(t, count)
}

func (f *publishFixture) mediaTemplate(count int) {
	f.t.Helper()
	require.NoError(f.t, f.s.SaveTgPublishTemplate(f.t.Context(), 10, request.TgPublishTemplateReq{
		ID: f.tpl.ID, BotRecordID: f.bot.ID, Name: "图集", Body: "{主图数} 主图 · {回复图片数} 回复 · {视频数} 视频", Mode: "media", PhotoCount: count, IntervalSeconds: 2,
	}))
}

func TestPublishMediaTemplatePhotoOverflow(t *testing.T) {
	f := newPublisher(t)
	f.target("-203", true)
	require.NoError(t, f.s.db.Where("resource_id = ? AND kind = ?", f.r.ID, "video").Delete(&model.TgResourceItem{}).Error)
	require.NotEmpty(t, f.plan().Routes[0].Blocked)
	f.mediaTemplate(1)
	r := f.plan().Routes[0]
	require.Empty(t, r.Blocked)
	require.Equal(t, []uint{f.items[0].ID}, r.PhotoIDs)
	require.Equal(t, []uint{f.items[1].ID}, r.ReplyPhotoIDs)
	require.Equal(t, "1 主图 · 1 回复 · 0 视频", r.Caption)
	f.mediaTemplate(2)
	r = f.plan().Routes[0]
	require.Empty(t, r.Blocked)
	require.Empty(t, r.ReplyPhotoIDs)
	require.Equal(t, "2 主图 · 0 回复 · 0 视频", r.Caption)
}

func TestPublishPhotoRepliesDoNotUseDailySlots(t *testing.T) {
	f := newPublisher(t)
	target := f.target("-201", true)
	f.mediaTemplate(1)
	f.setSchedule(target.ID, model.TgPublishSlot{Time: "09:00", Count: 2})
	f.items = f.items[:2]
	at := time.Date(2099, 1, 1, 1, 0, 0, 0, time.UTC)
	for _, day := range []int{0, 0, 1} {
		f.newScheduledResource(&at)
		task := f.task(target.ID)
		require.Len(t, task.PhotoIDs, 1)
		require.Len(t, task.ReplyPhotoIDs, 1)
		require.Empty(t, task.VideoIDs)
		require.True(t, at.AddDate(0, 0, day).Equal(task.ScheduledAt))
	}
}

func TestPublishScriptTargetedAlbum(t *testing.T) {
	f := newPublisher(t)
	ctx, db := t.Context(), f.s.db
	chosen := f.target("-201", true)
	f.target("-203", true)
	f.mediaTemplate(3)
	actor, off := UploadActor{OwnerID: 10}, false
	in := request.TgUploadReq{WarehouseID: f.warehouse.ID, Title: "相册 #摄影", RequestID: "album", MainPhotoCount: 1, Caption: "日落", AutoShare: &off, AutoPublish: true}
	for i := 1; i <= 3; i++ {
		in.Items = append(in.Items, uploadItems(fmt.Sprintf("%d.jpg", i), []byte{byte(i)})...)
	}
	for _, ids := range [][]uint{{}, {chosen.ID, chosen.ID}, {99999}, {0}} {
		in.TargetIDs = ids
		_, err := f.s.CreateTgUploadTask(ctx, actor, in)
		require.Error(t, err)
	}
	in.TargetIDs = []uint{chosen.ID}
	result, err := f.s.CreateTgUploadTask(ctx, actor, in)
	require.NoError(t, err)
	var task model.TgUploadTask
	require.NoError(t, db.First(&task, result.ID).Error)
	require.Equal(t, in.TargetIDs, task.PublishTargetIDs)
	require.NoError(t, db.Model(&task).Updates(map[string]any{"status": "sending", "lease": "worker"}).Error)
	for pos := 1; pos <= 3; pos++ {
		require.NoError(t, db.Model(&model.TgUploadFile{}).Where("task_id = ? AND position = ?", task.ID, pos).Updates(map[string]any{"file_id": fmt.Sprintf("document_%d", pos), "message_id": 200 + pos}).Error)
	}
	require.NoError(t, f.s.finishUpload(db, task, f.warehouse))
	var tasks []model.TgPublishTask
	require.NoError(t, db.Find(&tasks).Error)
	require.Len(t, tasks, 1)
	post := tasks[0]
	require.Equal(t, chosen.ID, post.TargetID)
	require.True(t, post.Automatic)
	require.Equal(t, in.Caption, post.Caption)
	require.Len(t, post.PhotoIDs, 1)
	require.Len(t, post.ReplyPhotoIDs, 2)
	require.Empty(t, post.VideoIDs)
	preview, err := f.s.PreviewTgPublish(ctx, 10, request.TgPublishPreviewReq{ResourceID: post.ResourceID})
	require.NoError(t, err)
	require.True(t, preview.Content.Direct)
	require.Empty(t, preview.Content.TargetIDs, "不能勾选已排队的目标或自动改选未指定的目标")
	require.Equal(t, post.ReplyPhotoIDs, preview.Content.ReplyPhotoIDs)
}
