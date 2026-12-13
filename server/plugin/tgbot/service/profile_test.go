package service

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"strings"
	"testing"

	common "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func TestProfileSync(t *testing.T) {
	ctx, s := t.Context(), testStore(t)
	require.NoError(t, s.CreateTgBot(ctx, 1, request.TgBotInfo{Name: "私有别名", Note: "测试备注", SealedToken: seal(t, s, mockToken)}))
	var bot model.TgBot
	require.NoError(t, s.db.First(&bot).Error)
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 320, 320)), nil))
	const initial = `{"ok":true,"result":{"id":123456789,"is_bot":true,"first_name":"订单","last_name":"通知","username":"Shop_Vault_bot","can_join_groups":true,"can_read_all_group_messages":false,"supports_inline_queries":false,"has_main_web_app":true,"can_connect_to_business":false}}`
	const photos = `{"ok":true,"result":{"photos":[[{"file_id":"small","file_unique_id":"s","width":80,"height":80},{"file_id":"large","file_unique_id":"a1","width":320,"height":320}]]}}`
	user, photo := initial, photos
	short := `{"ok":true,"result":{"short_description":"订单助手"}}`
	full := `{"ok":true,"result":{"description":"订阅订单状态变化"}}`
	downloads := 0
	s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "https", r.URL.Scheme)
		require.Equal(t, "api.telegram.org", r.URL.Host)
		var body string
		switch r.URL.Path {
		case "/bot" + mockToken + "/getMe":
			body = user
		case "/bot" + mockToken + "/getMyShortDescription":
			body = short
		case "/bot" + mockToken + "/getMyDescription":
			body = full
		case "/bot" + mockToken + "/getUserProfilePhotos":
			args, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			require.JSONEq(t, `{"user_id":123456789,"limit":1}`, string(args))
			body = photo
		case "/bot" + mockToken + "/getFile":
			args, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			require.JSONEq(t, `{"file_id":"large"}`, string(args))
			body = `{"ok":true,"result":{"file_path":"photos/test.jpg"}}`
		case "/file/bot" + mockToken + "/photos/test.jpg":
			require.Equal(t, http.MethodGet, r.Method)
			downloads++
			body = buf.String()
		default:
			t.Fatal("unexpected request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	sync := func() model.TgBotHealth {
		t.Helper()
		h, err := s.CheckTgBot(ctx, 1, bot.ID)
		require.NoError(t, err)
		require.Equal(t, "available", h.Status)
		require.NotNil(t, h.ProfileSyncedAt)
		return h
	}
	h := sync()
	require.Equal(t, "订单 通知", h.TelegramName)
	require.Equal(t, "Shop_Vault_bot", h.Username)
	require.True(t, h.DescriptionsCurrent)
	require.Equal(t, "订单助手", *h.ShortDescription)
	require.Equal(t, "订阅订单状态变化", *h.Description)
	require.True(t, *h.CanJoinGroups)
	require.True(t, *h.GroupPrivacy)
	require.False(t, *h.SupportsInlineQueries)
	require.True(t, *h.HasMainWebApp)
	require.False(t, *h.CanConnectToBusiness)
	require.Equal(t, "ready", h.AvatarStatus)
	thumb, err := jpeg.DecodeConfig(bytes.NewReader(h.Avatar))
	require.NoError(t, err)
	require.Equal(t, avatarSize, thumb.Width)
	require.Equal(t, avatarSize, thumb.Height)
	for _, word := range []string{"订单", "@Shop_Vault_bot", "Shop_Vault", "私有别名"} {
		list, total, err := s.GetTgBotList(ctx, 1, request.TgBotSearch{PageInfo: common.PageInfo{Page: 1, PageSize: 10, Keyword: word}})
		require.NoError(t, err)
		require.EqualValues(t, 1, total)
		row := list[0]
		require.Equal(t, "私有别名", row.Name)
		require.Equal(t, "测试备注", row.Note)
		require.Equal(t, h.Avatar, row.Avatar)
		require.Equal(t, h.Description, row.Description)
		require.Equal(t, h.ShortDescription, row.ShortDescription)
		require.Equal(t, h.GroupPrivacy, row.GroupPrivacy)
		require.Equal(t, h.CanConnectToBusiness, row.CanConnectToBusiness)
		require.Empty(t, row.AvatarKey)
		require.True(t, bot.UpdatedAt.Equal(row.UpdatedAt))
	}
	encoded, err := json.Marshal(h)
	require.NoError(t, err)
	for _, field := range []string{mockToken, "api.telegram.org", "avatarKey", "test.jpg", "file_id"} {
		require.NotContains(t, string(encoded), field)
	}
	require.Equal(t, "ready", sync().AvatarStatus)
	require.Equal(t, 1, downloads, "unchanged photo should reuse the thumbnail")
	user = strings.Replace(initial, "订单", "发货", 1)
	user = strings.Replace(user, `"can_read_all_group_messages":false`, `"can_read_all_group_messages":true`, 1)
	short = `{"ok":true,"result":{"short_description":""}}`
	full = `{"ok":true,"result":{"description":"` + mockToken + `"}}`
	photo = `{"ok":false,"error_code":429}`
	stale := sync()
	require.Equal(t, "发货 通知", stale.TelegramName)
	require.False(t, *stale.GroupPrivacy)
	require.False(t, stale.DescriptionsCurrent)
	require.Empty(t, *stale.ShortDescription)
	require.Equal(t, "订阅订单状态变化", *stale.Description)
	require.Equal(t, "unknown", stale.AvatarStatus)
	require.Equal(t, h.Avatar, stale.Avatar)
	photo = strings.Replace(photos, "a1", "a2", 1)
	require.Equal(t, "a2", sync().AvatarKey)
	require.Equal(t, 2, downloads)
	photo = `{"ok":true,"result":{"total_count":0,"photos":[]}}`
	removed := sync()
	require.Equal(t, "none", removed.AvatarStatus)
	require.Empty(t, removed.Avatar)
	var updated model.TgBot
	require.NoError(t, s.db.First(&updated, bot.ID).Error)
	require.Empty(t, updated.AvatarKey)
	require.Empty(t, updated.Avatar)
}
