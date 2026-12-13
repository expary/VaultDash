package service

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/stretchr/testify/require"
)

func TestChatProfileRefresh(t *testing.T) {
	ctx := t.Context()
	s, id := groupStore(t)
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 160, 160)), nil))
	photo := `,"photo":{"small_file_id":"chat-img","small_file_unique_id":"photo-A"}`
	address := `,"active_usernames":["ExampleChat"]`
	downloads := 0
	fail := false
	s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/bot" + mockToken + "/getChat":
			return testTelegramReply(200, `{"ok":true,"result":{"id":-333,"type":"channel","title":"资讯频道"`+photo+address+`}}`)
		case "/bot" + mockToken + "/getChatMember":
			return testTelegramReply(200, `{"ok":true,"result":{"status":"administrator","user":{"id":123456789}}}`)
		case "/bot" + mockToken + "/getChatMemberCount":
			body, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			require.JSONEq(t, `{"chat_id":-333}`, string(body))
			if fail {
				return testTelegramReply(429, `{"ok":false,"error_code":429}`)
			}
			return testTelegramReply(200, `{"ok":true,"result":251}`)
		case "/bot" + mockToken + "/getFile":
			body, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			require.JSONEq(t, `{"file_id":"chat-img"}`, string(body))
			if fail {
				return testTelegramReply(429, `{"ok":false,"error_code":429}`)
			}
			return testTelegramReply(200, `{"ok":true,"result":{"file_path":"photos/c.jpg"}}`)
		case "/file/bot" + mockToken + "/photos/c.jpg":
			downloads++
			return testTelegramReply(200, buf.String())
		default:
			t.Fatal("unexpected method")
		}
		return nil, nil
	})
	sync := func() model.TgBotGroup {
		t.Helper()
		result, err := s.VerifyTgBotGroup(ctx, 10, id, "-333")
		require.NoError(t, err)
		require.Len(t, result.Groups, 1)
		return result.Groups[0]
	}
	g := sync()
	require.Equal(t, "public", g.Visibility)
	require.Equal(t, "ExampleChat", g.Username)
	require.Equal(t, 251, *g.MemberCount)
	require.True(t, g.CountCurrent)
	require.NotEmpty(t, g.Avatar)
	require.Equal(t, "ready", g.AvatarStatus)
	require.Equal(t, "photo-A", g.AvatarKey)
	payload, err := json.Marshal(g)
	require.NoError(t, err)
	for _, secret := range []string{"chat-img", "photo-A", "photos/c.jpg", mockToken, "avatarKey"} {
		require.NotContains(t, string(payload), secret)
	}
	require.Equal(t, g.Avatar, sync().Avatar)
	require.Equal(t, 1, downloads)
	fail = true
	address = ""
	photo = `,"photo":{"small_file_id":"chat-img","small_file_unique_id":"photo-B"}`
	stale := sync()
	require.Equal(t, "private", stale.Visibility)
	require.Empty(t, stale.Username)
	require.False(t, stale.CountCurrent)
	require.Equal(t, 251, *stale.MemberCount)
	require.Equal(t, g.Avatar, stale.Avatar)
	require.Equal(t, "unknown", stale.AvatarStatus)
	fail = false
	require.Equal(t, "photo-B", sync().AvatarKey)
	require.Equal(t, 2, downloads)
	photo = ""
	cleared := sync()
	require.Empty(t, cleared.Avatar)
	require.Equal(t, "none", cleared.AvatarStatus)
	require.Empty(t, cleared.AvatarKey)
}
