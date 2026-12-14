package service

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/stretchr/testify/require"
)

func TestPublishDocumentSizeLimits(t *testing.T) {
	for _, tc := range []struct {
		name, mime, want string
		limit            int64
	}{
		{"large.JPG", "", "photo", 10 << 20},
		{"large.png", "", "photo", 10 << 20},
		{"large.MP4", "", "video", maxUploadFileSize},
		{"image", "image/jpeg", "photo", 10 << 20},
		{"movie", "video/mp4", "video", maxUploadFileSize},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := model.TgResourceItem{Kind: "document", FileID: "media", FileName: tc.name, MimeType: tc.mime}
			require.Equal(t, tc.want, publishKind(item), "未记录大小时保留候选，发送前检查实际文件")
			item.FileSize = tc.limit
			require.Equal(t, tc.want, publishKind(item))
			item.FileSize++
			require.Empty(t, publishKind(item))
			item.Kind = tc.want
			require.Equal(t, tc.want, publishKind(item), "原生媒体复用 file_id")
		})
	}
}

func TestPublishPreviewExcludesOversizedDocuments(t *testing.T) {
	f := newPublisher(t)
	g := f.target("-203", false)
	in := f.submit(g.ID)
	db := f.s.db
	require.NoError(t, db.Model(&f.items[0]).Updates(map[string]any{"kind": "document", "file_name": "cover.jpg", "file_size": (10 << 20) + 1}).Error)
	require.NoError(t, db.Model(&f.items[2]).Updates(map[string]any{"kind": "document", "file_name": "movie.mp4", "file_size": maxUploadFileSize + 1}).Error)

	v := f.plan()
	require.Len(t, v.Media, 2)
	require.Equal(t, []uint{f.items[1].ID}, v.Content.PhotoIDs)
	require.Equal(t, []uint{f.items[3].ID}, v.Content.VideoIDs)
	require.Empty(t, v.Routes[0].Blocked)
	require.Error(t, f.s.SubmitTgPublish(t.Context(), 10, in))
	require.NoError(t, f.s.SubmitTgPublish(t.Context(), 10, f.submit(g.ID)))
	task := f.task(g.ID)
	require.Equal(t, v.Content.PhotoIDs, task.PhotoIDs)
	require.Equal(t, v.Content.VideoIDs, task.VideoIDs)
}
