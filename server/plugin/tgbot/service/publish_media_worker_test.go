package service

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

// 使用启用但没有绑定分发规则或模板的目标，人工确认预览后投递。
func (f *publishFixture) directMediaTask(chat string, photos, videos []uint) model.TgPublishTask {
	t := f.t
	t.Helper()
	ctx := t.Context()
	require.NoError(t, f.s.db.Create(&model.TgBotGroup{BotRecordID: f.bot.ID, ChatID: chat, Title: "目的地"}).Error)
	require.NoError(t, f.s.SaveTgPublishTarget(ctx, f.bot.OwnerID, request.TgPublishTargetReq{BotRecordID: f.bot.ID, ChatID: chat, Enabled: true}))
	var target model.TgPublishTarget
	require.NoError(t, f.s.db.Where("chat_id = ?", chat).Take(&target).Error)
	content := request.TgPublishContent{
		Direct: true, Title: "测试", Caption: "主帖文案", TargetIDs: []uint{target.ID},
		PhotoIDs: []uint{f.items[0].ID}, ReplyPhotoIDs: photos, VideoIDs: videos,
	}
	preview, err := f.s.PreviewTgPublish(ctx, f.bot.OwnerID, request.TgPublishPreviewReq{ResourceID: f.r.ID, Content: &content})
	require.NoError(t, err)
	require.NoError(t, f.s.SubmitTgPublish(ctx, f.bot.OwnerID, request.TgPublishSubmitReq{
		TgPublishSaveReq: request.TgPublishSaveReq{ResourceID: f.r.ID, Content: &preview.Content, Version: preview.Version},
		TargetIDs:        content.TargetIDs,
	}))
	task := f.task(target.ID)
	require.Zero(t, task.RuleID)
	require.False(t, task.Automatic)
	require.Equal(t, content.Caption, task.Caption)
	return task
}

func TestMediaWorkerDirectMainOnly(t *testing.T) {
	f := newPublisher(t)
	task := f.directMediaTask("-201", nil, nil)
	done := f.step(task.TargetID)
	require.Equal(t, "success", done.Status)
	require.Zero(t, done.ReplyID)
	require.Nil(t, done.WaitSince)
	require.Equal(t, "sendPhoto", f.calls[len(f.calls)-1])
	post := f.payloads[len(f.payloads)-1]
	require.Equal(t, "-201", post["chat_id"])
	require.Equal(t, task.Caption, post["caption"])
	require.NotContains(t, post, "reply_parameters")
	require.False(t, f.s.claimPublish(t.Context(), &done))
}

func TestMediaWorkerChannelPhotoThenVideo(t *testing.T) {
	f := newPublisher(t)
	task := f.directMediaTask("-201", []uint{f.items[1].ID}, []uint{f.items[2].ID})
	post := f.step(task.TargetID)
	require.Equal(t, "waiting", post.Status)
	require.NoError(t, f.s.recordPublishForward(t.Context(), f.bot, f.forward(-202, post.PostID+1, 750)))
	require.Equal(t, "waiting", f.step(task.TargetID).Status)
	require.NoError(t, f.s.recordPublishForward(t.Context(), f.bot, f.forward(-202, post.PostID, 752)))
	f.send = func(method string, p map[string]any) (int, string) {
		require.Equal(t, "sendPhoto", method)
		require.Equal(t, f.items[1].FileID, p["photo"])
		return 429, publishLimitedResponse
	}
	limited := f.step(task.TargetID)
	assertPublishLimited(t, f, model.TgPublishTarget{ID: task.TargetID}, limited)
	require.Equal(t, post.PostID, limited.PostID)
	require.Zero(t, limited.SentPhotos)
	require.Zero(t, limited.SentVideos)
	f.send = nil
	for i, kind := range []string{"photo", "video"} {
		sent := f.step(task.TargetID)
		require.Equal(t, 1, sent.SentPhotos)
		require.Equal(t, i, sent.SentVideos)
		require.Equal(t, []string{"queued", "success"}[i], sent.Status)
		require.Equal(t, post.PostID, sent.PostID)
		require.EqualValues(t, 752, sent.ReplyID)
		p := f.payloads[len(f.payloads)-1]
		require.Equal(t, "-202", p["chat_id"])
		require.Equal(t, f.items[i+1].FileID, p[kind])
		require.Equal(t, task.Protect, p["protect_content"])
		require.NotContains(t, p, "caption")
		require.Equal(t, map[string]any{"message_id": float64(752), "allow_sending_without_reply": false}, p["reply_parameters"])
	}
	// 主帖一次，首张回复图限流一次并重试一次。
	require.Equal(t, 3, strings.Count(strings.Join(f.calls, "/"), "sendPhoto"))
	require.Equal(t, 1, strings.Count(strings.Join(f.calls, "/"), "sendVideo"))
}

func TestMediaWorkerGroupPhotoReceiptRecovery(t *testing.T) {
	f := newPublisher(t)
	task := f.directMediaTask("-203", []uint{f.items[1].ID}, nil)
	post := f.step(task.TargetID)
	require.Equal(t, "queued", post.Status)
	f.send = func(method string, p map[string]any) (int, string) {
		require.Equal(t, "sendPhoto", method)
		require.Equal(t, task.ChatID, p["chat_id"])
		require.EqualValues(t, post.PostID, p["reply_parameters"].(map[string]any)["message_id"])
		require.Equal(t, f.items[1].FileID, p["photo"])
		return 502, ""
	}
	uncertain := f.step(task.TargetID)
	require.Equal(t, "uncertain", uncertain.Status)
	require.Zero(t, uncertain.SentPhotos)
	action := request.TgPublishAction{ID: task.ID, Version: uncertain.Version, Action: "confirm"}
	require.NoError(t, f.s.UpdateTgPublishTask(t.Context(), f.bot.OwnerID, action))
	require.ErrorIs(t, f.s.UpdateTgPublishTask(t.Context(), f.bot.OwnerID, action), errPublishState)
	done := f.task(task.TargetID)
	require.Equal(t, 1, done.SentPhotos)
	require.Zero(t, done.SentVideos)
	require.Equal(t, "success", done.Status)
	require.Equal(t, 2, strings.Count(strings.Join(f.calls, "/"), "sendPhoto"))
}

func TestMediaWorkerGuards(t *testing.T) {
	f := newPublisher(t)
	db := f.s.db
	task := f.directMediaTask("-203", []uint{f.items[1].ID}, nil)
	check := func() error { _, err := publishItems(db, task, f.bot); return err }
	require.NoError(t, check())
	task.Automatic = true
	require.Error(t, check())
	task.Automatic = false
	task.ReplyPhotoIDs = []uint{f.items[3].ID + 1}
	require.ErrorIs(t, check(), errPublishMedia)
	task.ReplyPhotoIDs = nil
	require.NoError(t, db.Model(&model.TgPublishTarget{}).Where("id = ?", task.TargetID).Update("enabled", false).Error)
	require.Error(t, check())
}

func TestMediaWorkerPhotoPermissions(t *testing.T) {
	f := newPublisher(t)
	original := f.reply
	f.reply = func(method string, params map[string]any) (int, string) {
		if fmt.Sprint(params["chat_id"]) == "-203" {
			switch method {
			case "getChat":
				return 200, `{"ok":true,"result":{"id":-203,"type":"supergroup","title":"摄影群","permissions":{"can_send_photos":true,"can_send_videos":false}}}`
			case "getChatMember":
				return 200, fmt.Sprintf(`{"ok":true,"result":{"status":"member","user":{"id":%s}}}`, f.bot.BotID)
			}
		}
		return original(method, params)
	}
	task := f.directMediaTask("-203", []uint{f.items[1].ID}, nil)
	require.Equal(t, "queued", f.step(task.TargetID).Status)
	require.Equal(t, "success", f.step(task.TargetID).Status)
	task.VideoIDs = []uint{f.items[2].ID}
	_, err := f.s.inspectPublishTargetForTask(t.Context(), f.bot, mockToken, task.ChatID, &task)
	require.ErrorIs(t, err, errPublishRights)
	require.False(t, canPublishMedia(map[string]bool{"can_send_videos": true}, true, &task))
}

func TestMediaWorkerDocumentPhotoReply(t *testing.T) {
	f := newPublisher(t)
	dir := t.TempDir()
	t.Setenv("VAULTDASH_TG_FILES_DIR", dir)
	path := filepath.Join(dir, mockToken, "documents", "file_6.png")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
	require.NoError(t, os.WriteFile(path, []byte("image data"), 0600))
	f.s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/getFile") {
			return testTelegramReply(200, fmt.Sprintf(`{"ok":true,"result":{"file_path":%q}}`, path))
		}
		require.True(t, strings.HasSuffix(r.URL.Path, "/sendPhoto"))
		file, _, err := r.FormFile("photo")
		require.NoError(t, err)
		defer file.Close()
		data, err := io.ReadAll(file)
		require.NoError(t, err)
		require.Equal(t, "image data", string(data))
		require.Empty(t, r.FormValue("caption"))
		require.Equal(t, "-202", r.FormValue("chat_id"))
		require.JSONEq(t, `{"message_id":752,"allow_sending_without_reply":false}`, r.FormValue("reply_parameters"))
		return testTelegramReply(200, `{"ok":true,"result":{"message_id":902,"chat":{"id":-202}}}`)
	})
	task := model.TgPublishTask{ChatID: "-201", DiscussionID: "-202", PostID: 501, ReplyID: 752, ReplyPhotoIDs: []uint{1}, Caption: "主帖文案"}
	item := model.TgResourceItem{ID: 1, Kind: "document", FileName: "照片.png", FileID: "image"}
	msg, err := f.s.preparePublishMessage(t.Context(), mockToken, task, []model.TgResourceItem{item})
	require.NoError(t, err)
	defer msg.close()
	id, code, _ := msg.send(t.Context(), f.s.client, mockToken)
	require.Equal(t, http.StatusOK, code)
	require.EqualValues(t, 902, id)
}
