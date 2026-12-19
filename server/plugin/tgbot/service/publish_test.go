package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	res "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"github.com/stretchr/testify/require"
)

type publishFixture struct {
	*fileFixture
	r      model.TgResource
	cats   []uint
	tpl    model.TgPublishTemplate
	items  []model.TgResourceItem
	linked int
	send   func(string, map[string]any) (int, string)
}

func newPublisher(t *testing.T) *publishFixture {
	f := &publishFixture{fileFixture: newFileFixture(t), linked: -202}
	ctx := t.Context()
	bot := f.bot.ID
	db := f.s.db
	until := time.Now().UTC().Add(time.Hour)
	f.cfg.LeaseUntil = &until
	f.cfg.Lease = "receiver"
	require.NoError(t, db.Create(&f.cfg).Error)
	f.r = model.TgResource{OwnerID: 10, BotRecordID: bot, WarehouseID: f.warehouse.ID, Status: "ready", Title: "夜航 #旅行 #摄影", Description: "山与海", FileCount: 4, TotalSize: 10000}
	require.NoError(t, db.Create(&f.r).Error)
	for i, kind := range []string{"photo", "photo", "video", "video"} {
		it := model.TgResourceItem{OwnerID: 10, BotRecordID: bot, ResourceID: f.r.ID, Position: i + 1, SourceChatID: "-123", SourceMessageID: int64(i + 1), ChatID: "-123", Kind: kind, FileID: fmt.Sprintf("ref_%s_%d", kind, i)}
		require.NoError(t, db.Create(&it).Error)
		f.items = append(f.items, it)
	}
	for _, name := range []string{"旅行", "摄影"} {
		require.NoError(t, f.s.SaveTgPublishCategory(ctx, 10, request.TgPublishCategoryReq{BotRecordID: bot, Name: name}))
	}
	require.NoError(t, db.Model(&model.TgPublishCategory{}).Order("id").Pluck("id", &f.cats).Error)
	require.NoError(t, f.s.SaveTgPublishTemplate(ctx, 10, request.TgPublishTemplateReq{BotRecordID: bot, Name: "图集", Body: "{标题}\n{描述} · {视频数} 段 · {分类}", Mode: "video", PhotoCount: 3, IntervalSeconds: 2, Protect: true}))
	require.NoError(t, db.First(&f.tpl).Error)
	f.reply = func(method string, p map[string]any) (int, string) {
		switch method {
		case "getChat":
			chat := fmt.Sprint(p["chat_id"])
			kind := "supergroup"
			linked := 0
			if chat == "-201" {
				kind = "channel"
				linked = f.linked
			} else if chat == fmt.Sprint(f.linked) {
				linked = -201
			}
			return 200, fmt.Sprintf(`{"ok":true,"result":{"id":%s,"type":"%s","title":"目的地%s","linked_chat_id":%d}}`, chat, kind, chat, linked)
		case "getChatMember":
			return 200, fmt.Sprintf(`{"ok":true,"result":{"user":{"id":%s},"status":"administrator","can_post_messages":true}}`, f.bot.BotID)
		}
		if f.send != nil {
			if code, data := f.send(method, p); code != 0 {
				return code, data
			}
		}
		switch method {
		case "sendMediaGroup":
			return 200, fmt.Sprintf(`{"ok":true,"result":[{"message_id":501,"chat":{"id":%s}},{"message_id":502,"chat":{"id":%s}}]}`, p["chat_id"], p["chat_id"])
		case "sendVideo", "sendPhoto":
			return 200, fmt.Sprintf(`{"ok":true,"result":{"message_id":901,"chat":{"id":%s}}}`, p["chat_id"])
		}
		return 0, ""
	}
	return f
}
func (f *publishFixture) target(chat string, auto bool) model.TgPublishTarget {
	t := f.t
	t.Helper()
	ctx := t.Context()
	db := f.s.db
	require.NoError(t, db.Create(&model.TgBotGroup{BotRecordID: f.bot.ID, ChatID: chat, Title: "目的地", Type: "supergroup"}).Error)
	require.NoError(t, f.s.SaveTgPublishTarget(ctx, 10, request.TgPublishTargetReq{BotRecordID: f.bot.ID, ChatID: chat, Enabled: true}))
	var target model.TgPublishTarget
	require.NoError(t, db.Where("chat_id = ?", chat).Take(&target).Error)
	require.NoError(t, f.s.SaveTgPublishRule(ctx, 10, request.TgPublishRuleReq{TargetID: target.ID, TemplateID: f.tpl.ID, BotRecordID: f.bot.ID, Enabled: true, Automatic: auto, CategoryIDs: f.cats}))
	return target
}
func (f *publishFixture) plan() res.TgPublishPreview {
	f.t.Helper()
	v, err := f.s.PreviewTgPublish(f.t.Context(), 10, request.TgPublishPreviewReq{ResourceID: f.r.ID})
	require.NoError(f.t, err)
	return v
}
func (f *publishFixture) submit(ids ...uint) request.TgPublishSubmitReq {
	f.t.Helper()
	v := f.plan()
	return request.TgPublishSubmitReq{TgPublishSaveReq: request.TgPublishSaveReq{ResourceID: f.r.ID, Version: v.Version, Content: &v.Content}, TargetIDs: ids}
}
func (f *publishFixture) task(id uint) model.TgPublishTask {
	f.t.Helper()
	var task model.TgPublishTask
	require.NoError(f.t, f.s.db.Where("target_id = ?", id).Order("id DESC").Take(&task).Error)
	return task
}
func (f *publishFixture) step(id uint) model.TgPublishTask {
	t := f.t
	t.Helper()
	db := f.s.db
	task := f.task(id)
	require.NoError(t, db.Model(&model.TgPublishTarget{}).Where("id = ?", id).UpdateColumn("available_at", nil).Error)
	require.NoError(t, db.Model(&task).UpdateColumn("next_at", time.Now().UTC().Add(-time.Second)).Error)
	require.True(t, f.s.claimPublish(t.Context(), &task), "%#v", task)
	f.s.processPublish(t.Context(), task)
	return f.task(id)
}
func (f *publishFixture) forward(group, post, reply int64) *fileMessage {
	var m fileMessage
	require.NoError(f.t, json.Unmarshal(fmt.Appendf(nil, `{"message_id":%d,"is_automatic_forward":true,"chat":{"id":%d,"type":"supergroup"},"sender_chat":{"id":-201,"type":"channel"},"forward_origin":{"type":"channel","chat":{"id":-201,"type":"channel"},"message_id":%d}}`, reply, group, post), &m))
	return &m
}
func TestPublishPlanIsolationAndDedup(t *testing.T) {
	f := newPublisher(t)
	ctx := t.Context()
	s := f.s
	d := f.target("-202", false)
	c := f.target("-201", false)
	g := f.target("-203", false)
	v := f.plan()
	require.Len(t, v.Routes, 3)
	require.NotEmpty(t, v.Routes[0].Blocked)
	require.Empty(t, v.Routes[1].Blocked)
	require.Equal(t, "-202", v.Routes[1].DiscussionID)
	require.Equal(t, []string{"旅行", "摄影"}, v.Routes[2].Categories)
	require.Contains(t, v.Routes[2].Caption, "山与海 · 2 段")
	data, _ := json.Marshal(v)
	require.NotContains(t, string(data), "ref_photo")
	require.NotContains(t, string(data), mockToken)
	_, err := s.PreviewTgPublish(ctx, 11, request.TgPublishPreviewReq{ResourceID: f.r.ID})
	require.Error(t, err)
	require.Error(t, s.SubmitTgPublish(ctx, 10, f.submit(c.ID, d.ID)))
	require.Error(t, s.SubmitTgPublish(ctx, 10, f.submit(g.ID, g.ID)))
	in := f.submit(c.ID, g.ID)
	in.Content.VideoIDs = []uint{f.items[0].ID}
	require.Error(t, s.SubmitTgPublish(ctx, 10, in))
	in = f.submit(c.ID, g.ID)
	later := time.Now().UTC().Add(time.Hour)
	in.ScheduledAt = &later
	require.NoError(t, s.SubmitTgPublish(ctx, 10, in))
	require.Error(t, s.SubmitTgPublish(ctx, 10, in))
	task := f.task(g.ID)
	require.Equal(t, "queued", task.Status)
	require.False(t, s.claimPublish(ctx, &task))
	q := request.TgFileSearch{}
	q.Page = 1
	q.PageSize = 10
	rows, n, err := s.GetTgPublishResourceList(ctx, 10, q)
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	require.Equal(t, 2, rows[0].TaskCount)
	require.Len(t, rows[0].Categories, 2)
	rules, n, err := s.GetTgPublishRuleList(ctx, 10, q)
	require.NoError(t, err)
	require.EqualValues(t, 3, n)
	require.Len(t, rules[0].Categories, 2)
	_, n, err = s.GetTgPublishTaskList(ctx, 11, q)
	require.NoError(t, err)
	require.Zero(t, n)
	require.ErrorIs(t, s.DeleteTgPublishCategory(ctx, 10, f.cats[0]), errPublishUsed)
	require.Error(t, s.DeleteTgPublishTarget(ctx, 11, g.ID))
	require.ErrorIs(t, s.DeleteTgPublishRule(ctx, 10, task.RuleID), errPublishUsed)
	require.Error(t, s.UpdateTgPublishTask(ctx, 11, request.TgPublishAction{ID: task.ID, Version: task.Version, Action: "cancel"}))
	require.NoError(t, s.UpdateTgPublishTask(ctx, 10, request.TgPublishAction{ID: task.ID, Version: task.Version, Action: "cancel"}))
	require.NoError(t, s.SubmitTgPublish(ctx, 10, f.submit(g.ID)))
}
func TestPublishGroupAndChannelReplies(t *testing.T) {
	f := newPublisher(t)
	ctx := t.Context()
	c := f.target("-201", false)
	g := f.target("-203", false)
	require.NoError(t, f.s.SubmitTgPublish(ctx, 10, f.submit(c.ID, g.ID)))
	channel := f.step(c.ID)
	require.Equal(t, "waiting", channel.Status)
	require.EqualValues(t, 501, channel.PostID)
	require.Zero(t, channel.ReplyID)
	group := f.step(g.ID)
	require.Equal(t, "queued", group.Status)
	require.Equal(t, group.PostID, group.ReplyID)
	media := f.payloads[len(f.payloads)-1]["media"].([]any)
	require.Contains(t, media[0].(map[string]any)["caption"], "夜航")
	require.NotContains(t, media[1].(map[string]any), "caption")
	for _, m := range []*fileMessage{f.forward(-202, 502, 700), f.forward(-222, 501, 701)} {
		require.NoError(t, f.s.recordPublishForward(ctx, f.bot, m))
	}
	require.Equal(t, "waiting", f.step(c.ID).Status)
	require.NotContains(t, f.calls, "sendVideo")
	u := fileUpdate{UpdateID: 31, Message: f.forward(-202, 501, 752)}
	b, _ := json.Marshal(u)
	require.NoError(t, f.s.processFileBatch(ctx, f.bot, &f.cfg, mockToken, []json.RawMessage{b, b}))
	require.EqualValues(t, 32, f.cfg.Offset)
	for i := range 2 {
		for _, target := range []model.TgPublishTarget{g, c} {
			task := f.step(target.ID)
			require.Equal(t, i+1, task.SentVideos)
			p := f.payloads[len(f.payloads)-1]
			require.Equal(t, f.items[i+2].FileID, p["video"])
			require.Equal(t, true, p["protect_content"])
			reply := p["reply_parameters"].(map[string]any)
			require.Equal(t, false, reply["allow_sending_without_reply"])
			if target.ID == c.ID {
				require.Equal(t, "-202", p["chat_id"])
				require.EqualValues(t, 752, reply["message_id"])
			} else {
				require.Equal(t, "-203", p["chat_id"])
				require.EqualValues(t, 501, reply["message_id"])
			}
			if i == 1 {
				require.Equal(t, "success", task.Status)
			}
		}
	}
}
func TestPublishEarlyForwardAndBindingChange(t *testing.T) {
	f := newPublisher(t)
	ctx := t.Context()
	c := f.target("-201", false)
	require.NoError(t, f.s.SubmitTgPublish(ctx, 10, f.submit(c.ID)))
	f.send = func(method string, _ map[string]any) (int, string) {
		if method == "sendMediaGroup" {
			require.NoError(t, f.s.recordPublishForward(ctx, f.bot, f.forward(-202, 501, 752)))
		}
		return 0, ""
	}
	require.Equal(t, "waiting", f.step(c.ID).Status)
	f.linked = -909
	failed := f.step(c.ID)
	require.Equal(t, "failed", failed.Status)
	require.NotContains(t, f.calls, "sendVideo")
	f.linked = -202
	require.NoError(t, f.s.UpdateTgPublishTask(ctx, 10, request.TgPublishAction{ID: failed.ID, Version: failed.Version, Action: "retry"}))
	require.Equal(t, 1, f.step(c.ID).SentVideos)
	require.Equal(t, 1, strings.Count(strings.Join(f.calls, "/"), "sendMediaGroup"))
}
func TestPublishLimitAndUncertainRecovery(t *testing.T) {
	f := newPublisher(t)
	ctx := t.Context()
	g := f.target("-203", false)
	require.NoError(t, f.s.SubmitTgPublish(ctx, 10, f.submit(g.ID)))
	f.send = func(string, map[string]any) (int, string) {
		return 429, `{"ok":false,"error_code":429,"parameters":{"retry_after":45}}`
	}
	limited := f.step(g.ID)
	require.Equal(t, "queued", limited.Status)
	require.Greater(t, time.Until(limited.NextAt), 40*time.Second)
	f.send = func(string, map[string]any) (int, string) { return 200, `{"ok":true,"result":[]}` }
	uncertain := f.step(g.ID)
	require.Equal(t, "uncertain", uncertain.Status)
	require.True(t, uncertain.PendingReceipt)
	action := request.TgPublishAction{ID: uncertain.ID, Version: uncertain.Version, Action: "retry"}
	require.Error(t, f.s.UpdateTgPublishTask(ctx, 10, action))
	action.Action = "confirm"
	require.Error(t, f.s.UpdateTgPublishTask(ctx, 10, action))
	action.MessageID = 502
	require.NoError(t, f.s.UpdateTgPublishTask(ctx, 10, action))
	f.send = nil
	first := f.step(g.ID)
	require.Equal(t, 1, first.SentVideos)
	require.EqualValues(t, 502, first.ReplyID)
	require.NoError(t, f.s.db.Model(&first).Updates(map[string]any{"status": "sending", "lease": "stale", "pending_receipt": true}).Error)
	n := len(f.calls)
	next := f.step(g.ID)
	require.Equal(t, "uncertain", next.Status)
	require.Len(t, f.calls, n)
	require.ErrorIs(t, f.s.UpdateTgPublishTask(ctx, 10, action), errPublishState)
	action = request.TgPublishAction{ID: next.ID, Version: next.Version, Action: "confirm"}
	require.NoError(t, f.s.UpdateTgPublishTask(ctx, 10, action))
	require.Equal(t, "success", f.task(g.ID).Status)
}
func TestPublishDocumentMultipart(t *testing.T) {
	for _, name := range []string{"file_1.jpg", "file_1"} {
		t.Run(name, func(t *testing.T) {
			f := newPublisher(t)
			dir := t.TempDir()
			t.Setenv("VAULTDASH_TG_FILES_DIR", dir)
			base := filepath.Join(dir, mockToken, "documents")
			require.NoError(t, os.MkdirAll(base, 0700))
			require.NoError(t, os.WriteFile(filepath.Join(base, name), []byte("test image"), 0600))
			f.s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
				if strings.HasSuffix(r.URL.Path, "getFile") {
					return testTelegramReply(200, fmt.Sprintf(`{"ok":true,"result":{"file_path":%q}}`, filepath.Join(base, name)))
				}
				require.True(t, strings.HasSuffix(r.URL.Path, "sendMediaGroup"))
				require.NoError(t, r.ParseMultipartForm(1024))
				require.NotContains(t, r.FormValue("media"), mockToken)
				require.Contains(t, r.FormValue("media"), "attach://image1")
				for _, field := range []string{"image0", "image1"} {
					part, _, err := r.FormFile(field)
					require.NoError(t, err)
					b, err := io.ReadAll(part)
					require.NoError(t, err)
					require.Equal(t, "test image", string(b))
					part.Close()
				}
				return testTelegramReply(200, `{"ok":true,"result":[{"message_id":1,"chat":{"id":-203}},{"message_id":2,"chat":{"id":-203}}]}`)
			})
			item := model.TgResourceItem{Kind: "document", FileName: "封面.jpg", FileID: "doc"}
			msg, err := f.s.preparePublishMessage(t.Context(), mockToken, model.TgPublishTask{ChatID: "-203", Caption: "测试"}, []model.TgResourceItem{item, item})
			require.NoError(t, err)
			defer msg.close()
			id, code, _ := msg.send(t.Context(), f.s.client, mockToken)
			require.Equal(t, 200, code)
			require.EqualValues(t, 1, id)
			require.Nil(t, openTelegramFile(mockToken, filepath.Join(dir, "other", "documents", name)))
		})
	}
}

func TestPublishAutomaticRequiresOptInAndRespectsManualChannel(t *testing.T) {
	f := newPublisher(t)
	ctx := t.Context()
	db := f.s.db
	f.target("-202", true)
	f.target("-201", false)
	group := f.target("-203", true)
	f.target("-204", false)
	// 私聊管理员手动保存带标签的新合集，自动收录和文件名不触发。
	require.NoError(t, db.Model(&f.r).Update("status", "draft").Error)
	draft := model.TgFileDraft{OwnerID: 10, BotRecordID: f.bot.ID, ResourceID: f.r.ID, WarehouseID: f.warehouse.ID, SourceChatID: "700", UserID: "700"}
	require.NoError(t, db.Create(&draft).Error)
	require.NoError(t, f.s.finishDraft(ctx, f.bot, f.cfg, mockToken, draft))
	var tasks []model.TgPublishTask
	require.NoError(t, db.Find(&tasks).Error)
	require.Len(t, tasks, 1)
	require.Equal(t, group.ID, tasks[0].TargetID)
	require.True(t, tasks[0].Automatic)
	require.NotContains(t, f.calls, "sendMediaGroup")
	require.NoError(t, db.Model(&model.TgPublishRule{}).Where("id = ?", tasks[0].RuleID).Update("automatic", false).Error)
	require.Equal(t, "failed", f.step(group.ID).Status)
	require.NotContains(t, f.calls, "sendMediaGroup")
	v := f.plan()
	require.Len(t, v.Content.CategoryIDs, 2)
	require.Len(t, v.Routes, 4)
	require.NotEmpty(t, v.Routes[0].Blocked)
	require.Empty(t, v.Routes[1].Blocked)
}

func TestPublishScriptOptIn(t *testing.T) {
	f := newPublisher(t)
	ctx := t.Context()
	db := f.s.db
	group := f.target("-203", true)
	actor := UploadActor{OwnerID: 10}
	off := false
	in := request.TgUploadReq{WarehouseID: f.warehouse.ID, Title: "脚本合集", RequestID: "test-script", AutoShare: &off, AutoPublish: true, Items: append(uploadItems("a.jpg", []byte("image")), uploadItems("b.mp4", []byte("video"))...)}
	_, err := f.s.CreateTgUploadTask(ctx, actor, in)
	require.Error(t, err)
	in.Categories = []string{"不存在"}
	_, err = f.s.CreateTgUploadTask(ctx, actor, in)
	require.Error(t, err)
	in.Categories = []string{"摄影"}
	past := time.Now().Add(-time.Minute)
	in.ScheduledAt = &past
	_, err = f.s.CreateTgUploadTask(ctx, actor, in)
	require.Error(t, err)
	future := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	in.ScheduledAt, in.AutoPublish = &future, false
	_, err = f.s.CreateTgUploadTask(ctx, actor, in)
	require.Error(t, err)
	in.ScheduledAt = nil
	for i, auto := range []bool{false, true} {
		in.AutoPublish = auto
		if auto {
			in.ScheduledAt = &future
		}
		in.RequestID = fmt.Sprintf("test-script-%d", i)
		result, err := f.s.CreateTgUploadTask(ctx, actor, in)
		require.NoError(t, err)
		again, err := f.s.CreateTgUploadTask(ctx, actor, in)
		require.NoError(t, err)
		require.Equal(t, result.ID, again.ID)
		var task model.TgUploadTask
		require.NoError(t, db.First(&task, result.ID).Error)
		require.Equal(t, []uint{f.cats[1]}, task.PublishCategoryIDs)
		require.NoError(t, db.Model(&task).Updates(map[string]any{"status": "sending", "lease": "worker"}).Error)
		for pos := 1; pos <= 2; pos++ {
			require.NoError(t, db.Model(&model.TgUploadFile{}).Where("task_id = ? AND position = ?", task.ID, pos).Updates(map[string]any{"file_id": fmt.Sprintf("document_%d", pos), "message_id": 200 + i*10 + pos}).Error)
		}
		require.NoError(t, f.s.finishUpload(db, task, f.warehouse))
		require.NoError(t, db.First(&task, result.ID).Error)
		require.Equal(t, "success", task.Status)
		v, err := f.s.PreviewTgPublish(ctx, 10, request.TgPublishPreviewReq{ResourceID: task.ResourceID})
		require.NoError(t, err)
		require.Equal(t, []uint{f.cats[1]}, v.Content.CategoryIDs)
		var n int64
		require.NoError(t, db.Model(&model.TgPublishTask{}).Where("resource_id = ?", task.ResourceID).Count(&n).Error)
		require.EqualValues(t, i, n)
	}
	queued := f.task(group.ID)
	require.True(t, queued.Automatic)
	require.True(t, future.Equal(queued.ScheduledAt))
	require.True(t, future.Equal(queued.NextAt))
	require.False(t, f.s.claimPublish(ctx, &queued))
}

func TestPublishLinkSelectionAndStalePreview(t *testing.T) {
	f := newPublisher(t)
	ctx := t.Context()
	db := f.s.db
	g := f.target("-203", false)
	previous := f.submit(g.ID)
	tpl := request.TgPublishTemplateReq{ID: f.tpl.ID, BotRecordID: f.bot.ID, Name: "精选", Body: "{标题}", Mode: "link", PhotoCount: 1, IntervalSeconds: 3}
	require.Error(t, f.s.SaveTgPublishTemplate(ctx, 10, tpl))
	tpl.Body += " {链接}"
	require.NoError(t, f.s.SaveTgPublishTemplate(ctx, 10, tpl))
	require.ErrorIs(t, f.s.SubmitTgPublish(ctx, 10, previous), errPublishChanged)
	require.NotEmpty(t, f.plan().Routes[0].Blocked)
	share, err := createDefaultShare(db, f.cfg, f.r.ID)
	require.NoError(t, err)
	in := f.submit(g.ID)
	in.Content.Title = "独立文案"
	in.Content.PhotoIDs = []uint{f.items[1].ID}
	in.Content.VideoIDs = []uint{}
	plan, err := f.s.PreviewTgPublish(ctx, 10, request.TgPublishPreviewReq{ResourceID: f.r.ID, Content: in.Content})
	require.NoError(t, err)
	in.Version = plan.Version
	require.NoError(t, f.s.SaveTgPublishSelection(ctx, 10, in.TgPublishSaveReq))
	require.Equal(t, "独立文案", f.plan().Content.Title)
	var original model.TgResource
	require.NoError(t, db.First(&original, f.r.ID).Error)
	require.Equal(t, f.r.Title, original.Title)
	require.NoError(t, f.s.SubmitTgPublish(ctx, 10, f.submit(g.ID)))
	require.NoError(t, db.Model(&share).Update("enabled", false).Error)
	failed := f.step(g.ID)
	require.Equal(t, "failed", failed.Status)
	require.NotContains(t, f.calls, "sendPhoto")
	require.NoError(t, db.Model(&share).Update("enabled", true).Error)
	require.NoError(t, f.s.UpdateTgPublishTask(ctx, 10, request.TgPublishAction{ID: failed.ID, Version: failed.Version, Action: "retry"}))
	done := f.step(g.ID)
	require.Equal(t, "success", done.Status)
	require.Zero(t, done.SentVideos)
	require.Contains(t, done.Caption, share.Code)
	require.Equal(t, f.items[1].FileID, f.payloads[len(f.payloads)-1]["photo"])
}

func TestPublishDestinationGuardsAndWaitingTimeout(t *testing.T) {
	f := newPublisher(t)
	ctx := t.Context()
	db := f.s.db
	require.NoError(t, db.Create(&model.TgBotGroup{BotRecordID: f.bot.ID, ChatID: f.warehouse.ChatID, Title: "仓库", Type: "supergroup"}).Error)
	require.ErrorIs(t, f.s.SaveTgPublishTarget(ctx, 10, request.TgPublishTargetReq{BotRecordID: f.bot.ID, ChatID: f.warehouse.ChatID, Enabled: true}), errPublishWarehouse)
	c := f.target("-201", false)
	f.linked = 0
	require.ErrorIs(t, f.s.SaveTgPublishTarget(ctx, 10, request.TgPublishTargetReq{ID: c.ID, BotRecordID: f.bot.ID, ChatID: c.ChatID, Enabled: true}), errPublishLinked)
	f.linked = -202
	require.NoError(t, f.s.SubmitTgPublish(ctx, 10, f.submit(c.ID)))
	waiting := f.step(c.ID)
	require.NoError(t, db.Model(&waiting).Update("wait_since", time.Now().Add(-10*time.Minute)).Error)
	failed := f.step(c.ID)
	require.Equal(t, "failed", failed.Status)
	require.NotContains(t, f.calls, "sendVideo")
	require.NoError(t, f.s.recordPublishForward(ctx, f.bot, f.forward(-202, 501, 787)))
	require.NoError(t, f.s.UpdateTgPublishTask(ctx, 10, request.TgPublishAction{ID: failed.ID, Version: failed.Version, Action: "retry"}))
	require.Equal(t, 1, f.step(c.ID).SentVideos)
	require.Equal(t, 1, strings.Count(strings.Join(f.calls, "/"), "sendMediaGroup"))
}

func TestPublishDiscussionMemberPermissions(t *testing.T) {
	f := newPublisher(t)
	original := f.reply
	var canRead, canSendVideo bool
	f.reply = func(method string, p map[string]any) (int, string) {
		if method == "getMe" {
			return 200, fmt.Sprintf(`{"ok":true,"result":{"id":%s,"is_bot":true,"can_read_all_group_messages":%t}}`, f.bot.BotID, canRead)
		}
		if fmt.Sprint(p["chat_id"]) == "-202" {
			switch method {
			case "getChat":
				return 200, fmt.Sprintf(`{"ok":true,"result":{"id":-202,"type":"supergroup","title":"讨论组","linked_chat_id":-201,"permissions":{"can_send_videos":%t}}}`, canSendVideo)
			case "getChatMember":
				return 200, fmt.Sprintf(`{"ok":true,"result":{"status":"member","user":{"id":%s}}}`, f.bot.BotID)
			}
		}
		return original(method, p)
	}
	inspect := func(chat string) error {
		_, err := f.s.inspectPublishTarget(t.Context(), f.bot, mockToken, chat)
		return err
	}
	require.ErrorIs(t, inspect("-201"), errPublishRights)
	canSendVideo = true
	require.ErrorIs(t, inspect("-201"), errPublishPrivacy)
	canRead = true
	require.NoError(t, inspect("-201"))
	// 作为独立目标发布时还需要在该群发送图片的权限。
	require.ErrorIs(t, inspect("-202"), errPublishRights)
}
