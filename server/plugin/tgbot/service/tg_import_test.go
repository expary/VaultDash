package service

import (
	"encoding/json"
	"net/http"
	"path"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func TestImportTgMessagesKeepsAlbumAndIsIdempotent(t *testing.T) {
	f := enableUploadFixture(t)
	var copied int
	f.s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		method := path.Base(r.URL.Path)
		var params map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&params))
		switch method {
		case "copyMessage":
			copied++
			messageID := int64(9000 + copied)
			if copied == 1 {
				body := `{"ok":true,"result":{"message_id":9001,"chat":{"id":-123,"type":"supergroup"},"media_group_id":"source-album","photo":[{"file_id":"managed-photo","file_unique_id":"photo-key","file_size":12,"width":12,"height":12}]}}`
				return testTelegramReply(200, body)
			}
			body := `{"ok":true,"result":{"message_id":9002,"chat":{"id":-123,"type":"supergroup"},"media_group_id":"source-album","video":{"file_id":"managed-video","file_unique_id":"video-key","file_size":34,"file_name":"clip.mp4","mime_type":"video/mp4","duration":3}}}`
			_ = messageID
			return testTelegramReply(200, body)
		case "deleteMessage":
			return testTelegramReply(200, `{"ok":true,"result":true}`)
		default:
			t.Fatalf("unexpected method %s", method)
			return nil, nil
		}
	})
	actor := UploadActor{OwnerID: f.bot.OwnerID, WarehouseID: f.warehouse.ID}
	input := request.TgImportMessagesReq{WarehouseID: f.warehouse.ID, RequestID: "external-album-001", Title: "外部上传相册", Messages: []request.TgImportMessageReq{{MessageID: 701, MediaGroupID: "source-album"}, {MessageID: 702, MediaGroupID: "source-album"}}}
	result, err := f.s.ImportTgMessages(t.Context(), actor, input)
	require.NoError(t, err)
	require.NotZero(t, result.ResourceID)
	require.Equal(t, 2, result.FileCount)
	require.NotEmpty(t, result.ShareURL)
	require.Equal(t, 2, copied)
	var items []model.TgResourceItem
	require.NoError(t, f.s.db.Where("resource_id = ?", result.ResourceID).Order("position").Find(&items).Error)
	require.Len(t, items, 2)
	require.Equal(t, "photo", items[0].Kind)
	require.Equal(t, "video", items[1].Kind)
	require.Equal(t, "source-album", items[0].MediaGroupID)
	require.Equal(t, items[0].MediaGroupID, items[1].MediaGroupID)
	require.Equal(t, int64(701), items[0].SourceMessageID)
	require.Equal(t, int64(702), items[1].SourceMessageID)
	require.NotEqual(t, items[0].SourceMessageID, items[0].MessageID)
	second, err := f.s.ImportTgMessages(t.Context(), actor, input)
	require.NoError(t, err)
	require.Equal(t, result.ResourceID, second.ResourceID)
	require.Equal(t, 2, copied, "repeating requestId must not copy messages again")
}
