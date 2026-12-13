package service

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func testLocalPhoto(t *testing.T, name string, data []byte) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("VAULTDASH_TG_FILES_DIR", dir)
	file := filepath.Join(dir, mockToken, "photos", name)
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0700))
	require.NoError(t, os.WriteFile(file, data, 0600))
	body, err := json.Marshal(map[string]any{"ok": true, "result": telegramFile{Path: file, Size: len(data)}})
	require.NoError(t, err)
	return string(body)
}

func TestLocalStatusWithoutBot(t *testing.T) {
	s := testStore(t)
	calls := 0
	s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "http://127.0.0.1:8081/", r.URL.String())
		require.Empty(t, r.Header.Get("Authorization"))
		switch calls {
		case 1:
			return testTelegramReply(404, `{"ok":false,"error_code":404}`)
		case 2:
			return testTelegramReply(404, "not found")
		default:
			return nil, context.DeadlineExceeded
		}
	})
	t.Setenv("VAULTDASH_TG_FILES_DIR", "")
	require.False(t, s.GetTgBotEndpoint(t.Context()).LocalReady)
	t.Setenv("VAULTDASH_TG_FILES_DIR", filepath.Join(t.TempDir(), "missing"))
	require.False(t, s.GetTgBotEndpoint(t.Context()).LocalReady)
	require.Zero(t, calls)
	t.Setenv("VAULTDASH_TG_FILES_DIR", t.TempDir())
	status := s.GetTgBotEndpoint(t.Context())
	require.True(t, status.LocalReady)
	require.Equal(t, "http://127.0.0.1:8081", status.LocalAddress)
	require.EqualValues(t, 2000<<20, status.MaxFileSize)
	require.False(t, s.GetTgBotEndpoint(t.Context()).LocalReady)
	require.False(t, s.GetTgBotEndpoint(t.Context()).LocalReady)
	require.Equal(t, 3, calls)
}

func TestLegacyModesAlwaysUseLocalService(t *testing.T) {
	s, id := groupStore(t)
	require.NoError(t, s.db.Exec("ALTER TABLE telegram_bots ADD COLUMN api_mode TEXT NOT NULL DEFAULT 'cloud'").Error)
	calls := 0
	s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "http://127.0.0.1:8081/bot"+mockToken+"/getMe", r.URL.String())
		return testTelegramReply(200, `{"ok":true,"result":{"id":123456789,"is_bot":true}}`)
	})
	for _, mode := range []string{"cloud", "local", "switching"} {
		require.NoError(t, s.db.Exec("UPDATE telegram_bots SET api_mode = ? WHERE id = ?", mode, id).Error)
		health, err := s.CheckTgBot(t.Context(), 10, id)
		require.NoError(t, err)
		require.Equal(t, "available", health.Status)
		require.NoError(t, s.UpdateTgBot(t.Context(), 10, id, request.TgBotInfo{Name: mode}))
	}
	require.Equal(t, 3, calls)
	require.NoError(t, s.DeleteTgBot(t.Context(), 10, id))
}

func TestLocalUploadLimit(t *testing.T) {
	f := enableUploadFixture(t)
	actor := UploadActor{OwnerID: f.bot.OwnerID}
	in := request.TgUploadReq{WarehouseID: f.warehouse.ID, Items: uploadItems("video.mp4", []byte("fixture"))}
	in.Items[0].FileSize = 2000 << 20
	task, err := f.s.CreateTgUploadTask(t.Context(), actor, in)
	require.NoError(t, err)
	require.EqualValues(t, 2000<<20, task.TotalSize)
	in.Items[0].FileSize++
	_, err = f.s.CreateTgUploadTask(t.Context(), actor, in)
	require.ErrorContains(t, err, "2000 MB")
}
