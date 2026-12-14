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

func TestPublishAlbumFromPrivateUpload(t *testing.T) {
	f := newPublisher(t)
	target := f.target("-203", true)
	f.mediaTemplate(1)
	f.intake(f.privateMessage(10, 700, "/new 山景 #旅行"))
	// 首张作封面，其余按入库顺序保留两组相册和中间两个单独文件。
	for i, group := range []string{"", "a", "a", "", "", "b", "b"} {
		u := f.privateMessage(int64(11+i), 700, "")
		u.Message.Album = group
		media := fileMedia{ID: fmt.Sprintf("media-%d", i)}
		if i%2 == 0 {
			u.Message.Photo = []fileMedia{media}
		} else {
			u.Message.Video = &media
		}
		f.intake(u)
	}
	f.intake(f.privateMessage(18, 700, "/done"))
	task := f.task(target.ID)
	require.True(t, task.Automatic)
	var ids []uint
	require.NoError(t, f.s.db.Model(&model.TgResourceItem{}).Where("resource_id = ?", task.ResourceID).Order("position").Pluck("id", &ids).Error)
	require.Len(t, ids, 7)
	require.Equal(t, ids[:1], task.PhotoIDs)
	require.Equal(t, [][]uint{ids[1:3], ids[3:4], ids[4:5], ids[5:]}, task.ReplyBatches)
}

func TestPublishAlbumChannelReplies(t *testing.T) {
	f := newPublisher(t)
	ctx, db := t.Context(), f.s.db
	target := f.target("-201", false)
	f.mediaTemplate(1)
	// 入库顺序与条目 ID、媒体类型不同。主帖用第一张图，回复为一组视频和图片，再单发视频。
	photo, video, single := f.items[1], f.items[2], f.items[3]
	require.NoError(t, db.Model(&photo).Update("position", 3).Error)
	require.NoError(t, db.Model(&video).Update("position", 2).Error)
	stale := f.submit(target.ID)
	require.NoError(t, db.Model(&model.TgResourceItem{}).Where("id IN ?", []uint{video.ID, photo.ID}).Update("media_group_id", "album").Error)
	require.ErrorIs(t, f.s.SubmitTgPublish(ctx, f.bot.OwnerID, stale), errPublishChanged)
	batches := [][]uint{{video.ID, photo.ID}, {single.ID}}
	require.Equal(t, batches, f.plan().Routes[0].ReplyBatches)
	require.NoError(t, f.s.SubmitTgPublish(ctx, f.bot.OwnerID, f.submit(target.ID)))
	post := f.step(target.ID)
	require.Equal(t, batches, post.ReplyBatches)
	require.Equal(t, "waiting", post.Status)
	require.Equal(t, f.items[0].FileID, f.payloads[len(f.payloads)-1]["photo"])
	require.NoError(t, f.s.recordPublishForward(ctx, f.bot, f.forward(-202, post.PostID, 752)))

	f.send = func(method string, p map[string]any) (int, string) {
		require.Equal(t, "sendMediaGroup", method)
		require.Equal(t, "-202", p["chat_id"])
		require.Equal(t, map[string]any{"message_id": float64(752), "allow_sending_without_reply": false}, p["reply_parameters"])
		require.Equal(t, []any{
			map[string]any{"type": "video", "media": video.FileID},
			map[string]any{"type": "photo", "media": photo.FileID},
		}, p["media"])
		return 429, publishLimitedResponse
	}
	limited := f.step(target.ID)
	assertPublishLimited(t, f, target, limited)
	require.Zero(t, limited.SentPhotos)
	require.Zero(t, limited.SentVideos)
	album := f.payloads[len(f.payloads)-1]
	f.send = nil
	sent := f.step(target.ID)
	require.Equal(t, album, f.payloads[len(f.payloads)-1])
	require.Equal(t, "queued", sent.Status)
	require.Equal(t, 1, sent.SentPhotos)
	require.Equal(t, 1, sent.SentVideos)
	done := f.step(target.ID)
	require.Equal(t, "success", done.Status)
	require.Equal(t, 1, done.SentPhotos)
	require.Equal(t, 2, done.SentVideos)
	last := f.payloads[len(f.payloads)-1]
	require.Equal(t, "sendVideo", f.calls[len(f.calls)-1])
	require.Equal(t, single.FileID, last["video"])
	require.Equal(t, "-202", last["chat_id"])
	require.Equal(t, album["reply_parameters"], last["reply_parameters"])
}

func TestPublishAlbumIncompleteReceipt(t *testing.T) {
	for _, action := range []string{"confirm", "resend"} {
		t.Run(action, func(t *testing.T) {
			f := newPublisher(t)
			require.NoError(t, f.s.db.Model(&model.TgResourceItem{}).Where("resource_id = ?", f.r.ID).Update("media_group_id", "album").Error)
			// 同组一张作主图、一段视频未勾选，评论只发剩下的一图一视频。
			task := f.directMediaTask("-203", []uint{f.items[1].ID}, []uint{f.items[2].ID})
			post := f.step(task.TargetID)
			f.send = func(method string, p map[string]any) (int, string) {
				require.Equal(t, "sendMediaGroup", method)
				require.Len(t, p["media"], 2)
				require.EqualValues(t, post.PostID, p["reply_parameters"].(map[string]any)["message_id"])
				return 200, `{"ok":true,"result":[{"message_id":701,"chat":{"id":-203}}]}`
			}
			pending := f.step(task.TargetID)
			require.Equal(t, "uncertain", pending.Status)
			require.True(t, pending.PendingReceipt)
			require.Zero(t, pending.SentPhotos)
			require.Zero(t, pending.SentVideos)
			album := f.payloads[len(f.payloads)-1]
			in := request.TgPublishAction{ID: task.ID, Version: pending.Version, Action: action}
			require.NoError(t, f.s.UpdateTgPublishTask(t.Context(), f.bot.OwnerID, in))
			require.ErrorIs(t, f.s.UpdateTgPublishTask(t.Context(), f.bot.OwnerID, in), errPublishState)
			done := f.task(task.TargetID)
			attempts := 1
			if action == "resend" {
				attempts++
				f.send = nil
				done = f.step(task.TargetID)
				require.Equal(t, album, f.payloads[len(f.payloads)-1])
			}
			require.Equal(t, attempts, strings.Count(strings.Join(f.calls, "/"), "sendMediaGroup"))
			require.Equal(t, "success", done.Status)
			require.Equal(t, 1, done.SentPhotos)
			require.Equal(t, 1, done.SentVideos)
		})
	}
}

func TestPublishAlbumAutomaticSelection(t *testing.T) {
	f := newPublisher(t)
	db := f.s.db
	target := f.target("-203", true)
	f.mediaTemplate(1)
	photo, video, last := f.items[1].ID, f.items[2].ID, f.items[3].ID
	require.NoError(t, db.Model(&model.TgResourceItem{}).Where("resource_id = ?", f.r.ID).Update("media_group_id", "same").Error)
	require.NoError(t, db.Model(&f.items[1]).Update("source_chat_id", "-999").Error)
	require.Equal(t, [][]uint{{photo}, {video, last}}, f.plan().Routes[0].ReplyBatches)
	require.NoError(t, db.Model(&f.tpl).Update("video_limit", 1).Error)
	require.NoError(t, prepareNewPublish(db, f.r, f.cats, true, nil))
	require.Equal(t, [][]uint{{photo}, {video}}, f.task(target.ID).ReplyBatches)
}

func TestPublishAlbumNativePhotoAndDocumentVideo(t *testing.T) {
	f := newPublisher(t)
	photo, video := f.items[1], f.items[2]
	require.NoError(t, f.s.db.Model(&photo).Update("media_group_id", "album").Error)
	require.NoError(t, f.s.db.Model(&video).Updates(map[string]any{"media_group_id": "album", "kind": "document", "file_name": "clip.mp4"}).Error)
	task := f.directMediaTask("-203", []uint{photo.ID}, []uint{video.ID})
	post := f.step(task.TargetID)
	dir := t.TempDir()
	t.Setenv("VAULTDASH_TG_FILES_DIR", dir)
	path := filepath.Join(dir, mockToken, "documents", "file_2.mp4")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
	require.NoError(t, os.WriteFile(path, []byte("video data"), 0600))
	f.send = func(method string, p map[string]any) (int, string) {
		require.Equal(t, "getFile", method)
		require.Equal(t, video.FileID, p["file_id"])
		return 200, fmt.Sprintf(`{"ok":true,"result":{"file_path":%q}}`, path)
	}
	transport := f.s.client.Transport
	f.s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(r.URL.Path, "/sendMediaGroup") {
			return transport.RoundTrip(r)
		}
		file, header, err := r.FormFile("image1")
		require.NoError(t, err)
		defer file.Close()
		require.Len(t, r.MultipartForm.File, 1)
		require.Equal(t, "video.mp4", header.Filename)
		data, err := io.ReadAll(file)
		require.NoError(t, err)
		require.Equal(t, "video data", string(data))
		require.Equal(t, task.ChatID, r.FormValue("chat_id"))
		require.JSONEq(t, fmt.Sprintf(`{"message_id":%d,"allow_sending_without_reply":false}`, post.PostID), r.FormValue("reply_parameters"))
		require.JSONEq(t, fmt.Sprintf(`[{"type":"photo","media":%q},{"type":"video","media":"attach://image1"}]`, photo.FileID), r.FormValue("media"))
		return testTelegramReply(200, `{"ok":true,"result":[{"message_id":902,"chat":{"id":-203}},{"message_id":903,"chat":{"id":-203}}]}`)
	})
	done := f.step(task.TargetID)
	require.Equal(t, "success", done.Status)
	require.Equal(t, 1, done.SentPhotos)
	require.Equal(t, 1, done.SentVideos)
}

func TestPublishAlbumLegacyTask(t *testing.T) {
	f := newPublisher(t)
	require.NoError(t, f.s.db.Model(&model.TgResourceItem{}).Where("resource_id = ?", f.r.ID).Update("media_group_id", "album").Error)
	task := f.directMediaTask("-203", []uint{f.items[1].ID}, []uint{f.items[2].ID})
	// 升级前已发过图片的任务只能续发视频，不能重组相册重发图片。
	require.NoError(t, f.s.db.Model(&task).Updates(map[string]any{"reply_batches": nil, "post_id": 500, "reply_id": 500, "sent_photos": 1}).Error)
	done := f.step(task.TargetID)
	require.Equal(t, "success", done.Status)
	require.Equal(t, "sendVideo", f.calls[len(f.calls)-1])
	require.Equal(t, f.items[2].FileID, f.payloads[len(f.payloads)-1]["video"])
}

func TestPublishAlbumBoundsAndProgress(t *testing.T) {
	p := publishPlan{}
	var photos []uint
	for id := uint(1); id <= 11; id++ {
		p.items = append(p.items, model.TgResourceItem{ID: id, SourceChatID: "123", MediaGroupID: "group"})
		photos = append(photos, id)
	}
	require.Equal(t, [][]uint{photos[:10], photos[10:]}, p.replyBatches(photos, nil))
	task := model.TgPublishTask{ReplyPhotoIDs: []uint{1, 2}, VideoIDs: []uint{3}, ReplyBatches: [][]uint{{3, 1}, {2}}}
	for _, broken := range [][][]uint{{}, {{1, 3}, {}}, {{1, 3}, {1}}, {{3, 1}, {4}}, {{1, 3}}} {
		bad := task
		bad.ReplyBatches = broken
		_, _, err := nextPublishReply(bad)
		require.ErrorIs(t, err, errPublishState)
	}
	task.SentPhotos = 1
	_, _, err := nextPublishReply(task)
	require.ErrorIs(t, err, errPublishState, "不从相册中间续发")
	task.SentVideos = 1
	ids, count, err := nextPublishReply(task)
	require.NoError(t, err)
	require.Equal(t, []uint{2}, ids)
	require.Equal(t, 1, count)
}
