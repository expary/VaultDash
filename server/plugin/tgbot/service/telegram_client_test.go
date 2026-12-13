package service

import (
	"net/http"
	"path"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func TestSwitchBotToLocalAndBackWithoutLocalProbe(t *testing.T) {
	ctx, s := t.Context(), testStore(t)
	t.Setenv("VAULTDASH_TG_FILES_DIR", t.TempDir())
	require.NoError(t, s.CreateTgBot(ctx, 1, request.TgBotInfo{SealedToken: seal(t, s, mockToken)}))
	var bot model.TgBot
	require.NoError(t, s.db.First(&bot).Error)
	var calls []string
	s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet && r.URL.Path == "/" {
			return testTelegramReply(404, "{\"ok\":false,\"error_code\":404}")
		}
		method := path.Base(r.URL.Path)
		calls = append(calls, r.URL.Host+"/"+method)
		switch method {
		case "getWebhookInfo":
			return testTelegramReply(200, "{\"ok\":true,\"result\":{\"url\":\"\"}}")
		case "logOut":
			return testTelegramReply(200, "{\"ok\":true,\"result\":true}")
		default:
			t.Fatalf("unexpected Telegram method %s", method)
			return nil, nil
		}
	})
	require.NoError(t, s.SwitchTgBotEndpoint(ctx, 1, request.TgBotEndpointReq{ID: bot.ID, Mode: "local", Confirm: true}))
	require.Equal(t, []string{"api.telegram.org/getWebhookInfo", "api.telegram.org/logOut"}, calls)
	require.NoError(t, s.db.First(&bot, bot.ID).Error)
	require.Equal(t, "local", bot.APIMode)
	require.NotNil(t, bot.CloudAfter)
	require.Empty(t, bot.APISwitchTo)

	// Going back to cloud must work even when the local service is unavailable.
	oldCloudAfter := time.Now().UTC().Add(-11 * time.Minute)
	require.NoError(t, s.db.Model(&bot).Update("cloud_after", oldCloudAfter).Error)
	t.Setenv("VAULTDASH_TG_FILES_DIR", "")
	calls = nil
	s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "127.0.0.1:8081" {
			t.Fatalf("expected the old local endpoint, got %s", r.URL.Host)
		}
		method := path.Base(r.URL.Path)
		calls = append(calls, method)
		if method == "getWebhookInfo" {
			return testTelegramReply(200, "{\"ok\":true,\"result\":{\"url\":\"\"}}")
		}
		if method == "logOut" {
			return testTelegramReply(200, "{\"ok\":true,\"result\":true}")
		}
		t.Fatalf("unexpected Telegram method %s", method)
		return nil, nil
	})
	require.NoError(t, s.SwitchTgBotEndpoint(ctx, 1, request.TgBotEndpointReq{ID: bot.ID, Mode: "cloud", Confirm: true}))
	require.Equal(t, []string{"getWebhookInfo", "logOut"}, calls)
	var finalBot model.TgBot
	require.NoError(t, s.db.First(&finalBot, bot.ID).Error)
	require.Equal(t, "cloud", finalBot.APIMode)
	require.Nil(t, finalBot.CloudAfter)
}

func TestResumeSwitchAfterRemoteLogout(t *testing.T) {
	ctx, s := t.Context(), testStore(t)
	t.Setenv("VAULTDASH_TG_FILES_DIR", t.TempDir())
	require.NoError(t, s.CreateTgBot(ctx, 1, request.TgBotInfo{SealedToken: seal(t, s, mockToken)}))
	var bot model.TgBot
	require.NoError(t, s.db.First(&bot).Error)
	require.NoError(t, s.db.Model(&bot).Updates(map[string]any{"api_mode": "switching", "api_switch_from": "cloud", "api_switch_to": "local"}).Error)
	var calls []string
	s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet && r.URL.Path == "/" {
			return testTelegramReply(404, "{\"ok\":false,\"error_code\":404}")
		}
		method := path.Base(r.URL.Path)
		calls = append(calls, r.URL.Host+"/"+method)
		switch method {
		case "logOut":
			return testTelegramReply(401, "{\"ok\":false,\"error_code\":401}")
		case "getMe":
			return testTelegramReply(200, "{\"ok\":true,\"result\":{\"id\":123456789,\"is_bot\":true}}")
		default:
			t.Fatalf("unexpected Telegram method %s", method)
			return nil, nil
		}
	})
	result, err := s.GetTgBotEndpoint(ctx, 1, bot.ID)
	require.NoError(t, err)
	require.Equal(t, "switching", result.Mode)
	require.Equal(t, "local", result.SwitchTo)
	require.NoError(t, s.SwitchTgBotEndpoint(ctx, 1, request.TgBotEndpointReq{ID: bot.ID, Mode: "local", Confirm: true}))
	require.Equal(t, []string{"api.telegram.org/logOut", "127.0.0.1:8081/getMe"}, calls)
	require.NoError(t, s.db.First(&bot, bot.ID).Error)
	require.Equal(t, "local", bot.APIMode)
	require.NotNil(t, bot.CloudAfter)
	require.Empty(t, bot.APISwitchFrom)
	require.Empty(t, bot.APISwitchTo)
	require.Empty(t, bot.APISwitchLease)
	require.Nil(t, bot.APISwitchUntil)
}
