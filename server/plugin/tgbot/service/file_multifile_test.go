package service

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/stretchr/testify/require"
)

// 私聊相册可能分多次到达。重放更新和重启接收器都不应多转存或生成第二个链接。
func TestFilePrivateAlbumAcrossBatches(t *testing.T) {
	f := newFileFixture(t)
	ctx, db := t.Context(), f.s.db
	until := time.Now().UTC().Add(time.Minute)
	f.cfg.AutoCollect, f.cfg.Lease, f.cfg.LeaseUntil = true, "test-album", &until
	require.NoError(t, db.Create(&f.cfg).Error)
	var updates []json.RawMessage
	for i := 1; i <= 3; i++ {
		u := f.privateMessage(int64(i), 700, "")
		u.Message.Album = "album-1"
		u.Message.Video = &fileMedia{ID: fmt.Sprintf("video-%d", i), Name: fmt.Sprintf("第%d集.mp4", i), Size: int64(100 * i)}
		raw, err := json.Marshal(u)
		require.NoError(t, err)
		updates = append(updates, raw)
	}
	process := func(batch []json.RawMessage) {
		t.Helper()
		require.NoError(t, f.s.processFileBatch(ctx, f.bot, &f.cfg, mockToken, batch))
	}
	process(updates[:2])
	process(updates[1:])
	var draft model.TgFileDraft
	require.NoError(t, db.First(&draft).Error)
	require.NoError(t, db.Model(&draft).UpdateColumn("updated_at", time.Now().UTC().Add(-3*time.Second)).Error)
	restored, err := NewTgBotService(db)
	require.NoError(t, err)
	restored.client.Transport = f.s.client.Transport
	f.s = restored
	f.cfg, err = f.s.GetTgFileConfig(ctx, f.bot.OwnerID, f.bot.ID)
	require.NoError(t, err)
	require.EqualValues(t, 4, f.cfg.Offset)
	process(updates)
	process(nil)
	var shares []model.TgShare
	require.NoError(t, db.Find(&shares).Error)
	require.Len(t, shares, 1)
	detail, err := f.s.GetTgResource(ctx, f.bot.OwnerID, shares[0].ResourceID)
	require.NoError(t, err)
	require.Equal(t, "ready", detail.Resource.Status)
	require.Equal(t, 3, detail.Resource.FileCount)
	require.EqualValues(t, 600, detail.Resource.TotalSize)
	require.Len(t, detail.Items, 3)
	var copied []int
	for i, method := range f.calls {
		if method == "copyMessage" {
			data := f.payloads[i]
			require.Equal(t, f.warehouse.ChatID, data["chat_id"])
			require.EqualValues(t, 700, data["from_chat_id"])
			copied = append(copied, int(data["message_id"].(float64)))
		}
	}
	require.Equal(t, []int{1, 2, 3}, copied)
	for i, item := range detail.Items {
		require.Equal(t, i+1, item.Position)
		require.Equal(t, "album-1", item.MediaGroupID)
		require.Equal(t, fmt.Sprintf("第%d集.mp4", i+1), item.FileName)
	}
	start := f.privateMessage(10, 900, "/start "+shares[0].Code)
	raw, err := json.Marshal(start)
	require.NoError(t, err)
	process([]json.RawMessage{raw, raw})
	f.tick()
	f.tick()
	var sent []string
	for i, method := range f.calls {
		if method == "sendMediaGroup" {
			require.EqualValues(t, 900, f.payloads[i]["chat_id"])
			group := f.payloads[i]["media"].([]any)
			require.Len(t, group, 3)
			for _, entry := range group {
				sent = append(sent, entry.(map[string]any)["media"].(string))
			}
		}
	}
	require.Equal(t, []string{"video-1", "video-2", "video-3"}, sent)
	require.Equal(t, "success", f.job().Status)
	require.Equal(t, 3, f.job().SentFiles)
	require.NoError(t, db.First(&shares[0]).Error)
	require.Equal(t, 1, shares[0].Claims)
	require.Zero(t, shares[0].Reserved)
}

// 手动合集中的独立文件、说明文字和多个相册必须保持原始边界及发送顺序。
func TestFilePrivateMixedCollection(t *testing.T) {
	f := newFileFixture(t)
	f.cfg.AutoCollect = true
	f.intake(f.privateMessage(1, 700, "/new 多文件"))
	f.intake(f.privateMessage(2, 700, "第一章"))
	for i, kind := range []string{"document", "photo", "video", "document", "document", "audio", "audio"} {
		u := f.privateMessage(int64(i+3), 700, "")
		media := fileMedia{ID: fmt.Sprintf("file-%d", i), Size: int64(100 + i)}
		switch kind {
		case "document":
			u.Message.Document = &media
			if i > 0 {
				u.Message.Album = "docs"
			}
		case "photo":
			u.Message.Photo = []fileMedia{{ID: "thumb", Size: 1}, media}
			u.Message.Album = "visual"
		case "video":
			u.Message.Video = &media
			u.Message.Album = "visual"
		case "audio":
			u.Message.Audio = &media
			u.Message.Album = "tracks"
		}
		f.intake(u)
		f.intake(u)
	}
	f.intake(f.privateMessage(10, 700, "/preview"))
	f.intake(f.privateMessage(11, 700, "/done"))
	var shares []model.TgShare
	require.NoError(t, f.s.db.Find(&shares).Error)
	require.Len(t, shares, 1)
	var items []model.TgResourceItem
	require.NoError(t, f.s.db.Where("resource_id = ?", shares[0].ResourceID).Order("position").Find(&items).Error)
	require.Len(t, items, 8)
	var stored int
	for _, method := range f.calls {
		if method == "copyMessage" {
			stored++
		}
	}
	require.Equal(t, len(items), stored)
	f.start(20, 900, shares[0].Code)
	from := len(f.calls)
	for range 6 {
		f.tick()
	}
	var batches [][]string
	for i, method := range f.calls[from:] {
		data := f.payloads[from+i]
		switch method {
		case "copyMessage":
			require.Less(t, len(batches), 2)
			require.Equal(t, f.warehouse.ChatID, data["from_chat_id"])
			require.EqualValues(t, items[len(batches)].MessageID, data["message_id"])
			batches = append(batches, []string{items[len(batches)].Kind})
		case "sendMediaGroup":
			var album []string
			for _, entry := range data["media"].([]any) {
				media := entry.(map[string]any)
				album = append(album, media["type"].(string)+"/"+media["media"].(string))
			}
			batches = append(batches, album)
		default:
			require.Equal(t, "editMessageText", method)
			continue
		}
		require.EqualValues(t, 900, data["chat_id"])
		require.Equal(t, true, data["protect_content"])
	}
	require.Equal(t, [][]string{{"text"}, {"document"}, {"photo/file-1", "video/file-2"}, {"document/file-3", "document/file-4"}, {"audio/file-5", "audio/file-6"}}, batches)
	job := f.job()
	require.Equal(t, "success", job.Status)
	require.Equal(t, 8, job.SentCount)
	require.Equal(t, 7, job.SentFiles)
	require.Equal(t, job.TotalFiles, job.SentFiles)
	require.NoError(t, f.s.db.First(&shares[0]).Error)
	require.Equal(t, 1, shares[0].Claims)
	require.Zero(t, shares[0].Reserved)
}

// 已确认的首批不应随第二批的限流重试而重发，整套发完才扣一次名额。
func TestFileMultiBatchRetryAfterFirstAlbum(t *testing.T) {
	f := newFileFixture(t)
	f.cfg.MaxClaims = 1
	share := f.makeSet(23)
	f.start(100, 900, share.Code)
	var attempts [][]string
	f.reply = func(method string, data map[string]any) (int, string) {
		if method != "sendMediaGroup" {
			return 0, ""
		}
		var album []string
		for _, media := range data["media"].([]any) {
			album = append(album, media.(map[string]any)["media"].(string))
		}
		attempts = append(attempts, album)
		if len(attempts) == 2 {
			return 429, `{"ok":false,"error_code":429,"parameters":{"retry_after":15}}`
		}
		return 0, ""
	}
	f.tick()
	f.tick()
	paused := f.job()
	require.Equal(t, 10, paused.SentFiles)
	require.True(t, paused.Reserved)
	require.Equal(t, 1, paused.Attempts)
	require.NoError(t, f.s.db.First(&share, share.ID).Error)
	require.Equal(t, 1, share.Reserved)
	require.Zero(t, share.Claims)
	restored, err := NewTgBotService(f.s.db)
	require.NoError(t, err)
	restored.client.Transport = f.s.client.Transport
	f.s = restored
	require.NoError(t, f.s.processFileDeliveries(t.Context(), f.bot, f.cfg, mockToken, make(fileDeliveryPace)))
	require.Len(t, attempts, 2)
	f.tick()
	f.tick()
	f.tick()
	require.Len(t, attempts, 4)
	require.Equal(t, attempts[1], attempts[2])
	var sent []string
	for _, i := range []int{0, 2, 3} {
		sent = append(sent, attempts[i]...)
	}
	require.Len(t, sent, 23)
	for i, item := range sent {
		require.Equal(t, fmt.Sprintf("video-%02d", i), item)
	}
	job := f.job()
	require.Equal(t, "success", job.Status)
	require.Equal(t, 23, job.SentFiles)
	require.Zero(t, job.Attempts)
	require.NoError(t, f.s.db.First(&share, share.ID).Error)
	require.Zero(t, share.Reserved)
	require.Equal(t, 1, share.Claims)
}
