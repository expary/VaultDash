package service

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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

func TestAvatarFromResolvedStateDirectory(t *testing.T) {
	for _, name := range []string{"test.jpg", "file_6"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			state := filepath.Join(dir, "private", "state")
			link := filepath.Join(dir, "state")
			require.NoError(t, os.MkdirAll(state, 0700))
			require.NoError(t, os.Symlink(state, link))
			t.Setenv("VAULTDASH_TG_FILES_DIR", filepath.Join(link, "files"))
			var jpg bytes.Buffer
			require.NoError(t, jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 32, 32)), nil))
			path := filepath.Join(state, "files", mockToken, "photos", name)
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
			require.NoError(t, os.WriteFile(path, jpg.Bytes(), 0600))
			require.NotEmpty(t, localAvatar(mockToken, path))
			require.NotEmpty(t, localAvatar(mockToken, filepath.Join(link, "files", mockToken, "photos", name)))
			require.Empty(t, localAvatar("987654321:TEST_ONLY_abcdefghijklmnop", path))
			require.Empty(t, localAvatar(mockToken, filepath.Join(dir, "alternate", mockToken, "photos", name)))
		})
	}
}

func TestOpenTelegramFileNames(t *testing.T) {
	for _, sample := range []struct {
		name, file string
		tilde      bool
	}{
		{name: "jpeg", file: "photos/file_6.jpg"},
		{name: "png", file: "documents/file_6.png"},
		{name: "photo without extension", file: "photos/file_6"},
		{name: "document without extension", file: "documents/file_6"},
		{name: "tilde bot folder", file: "photos/file_6", tilde: true},
	} {
		t.Run(sample.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("VAULTDASH_TG_FILES_DIR", dir)
			folder := mockToken
			if sample.tilde {
				folder = strings.Replace(mockToken, ":", "~", 1)
			}
			path := filepath.Join(dir, folder, filepath.FromSlash(sample.file))
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
			require.NoError(t, os.WriteFile(path, []byte("local media"), 0600))
			file := openTelegramFile(mockToken, path)
			require.NotNil(t, file)
			t.Cleanup(func() { file.Close() })
			data, err := io.ReadAll(file)
			require.NoError(t, err)
			require.Equal(t, "local media", string(data))
		})
	}
}

func TestOpenTelegramFileRejectsEscapes(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("VAULTDASH_TG_FILES_DIR", dir)
	const otherToken = "987654321:TEST_ONLY_abcdefghijklmnop"
	for _, token := range []string{mockToken, otherToken} {
		path := filepath.Join(dir, token, "photos", "file_6.jpg")
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
		require.NoError(t, os.WriteFile(path, []byte("media"), 0600))
	}
	outside := filepath.Join(t.TempDir(), "file_6.jpg")
	require.NoError(t, os.WriteFile(outside, []byte("outside media"), 0600))
	linkedFile := filepath.Join(dir, mockToken, "photos", "linked.jpg")
	require.NoError(t, os.Symlink(outside, linkedFile))
	linkedDirectory := filepath.Join(dir, mockToken, "external")
	require.NoError(t, os.Symlink(filepath.Dir(outside), linkedDirectory))
	for _, sample := range []struct{ name, path string }{
		{"other bot", filepath.Join(dir, otherToken, "photos", "file_6.jpg")},
		{"outside root", outside},
		{"cross bot traversal", filepath.Join(dir, mockToken) + "/../" + otherToken + "/photos/file_6.jpg"},
		{"outside traversal", filepath.Join(dir, mockToken) + "/../../" + filepath.Base(filepath.Dir(outside)) + "/file_6.jpg"},
		{"external file symlink", linkedFile},
		{"external directory symlink", filepath.Join(linkedDirectory, "file_6.jpg")},
		{"relative path", mockToken + "/photos/file_6.jpg"},
	} {
		t.Run(sample.name, func(t *testing.T) {
			file := openTelegramFile(mockToken, sample.path)
			if file != nil {
				t.Cleanup(func() { file.Close() })
			}
			require.Nil(t, file)
		})
	}
}
