package service

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/stretchr/testify/require"
)

const publishLimitedResponse = `{"ok":false,"error_code":429,"parameters":{"retry_after":45}}`

func assertPublishLimited(t *testing.T, f *publishFixture, target model.TgPublishTarget, task model.TgPublishTask) {
	t.Helper()
	require.Equal(t, "queued", task.Status)
	require.False(t, task.PendingReceipt)
	require.Greater(t, time.Until(task.NextAt), 40*time.Second)
	require.NoError(t, f.s.db.First(&target, target.ID).Error)
	require.NotNil(t, target.AvailableAt)
	require.True(t, task.NextAt.Equal(*target.AvailableAt))
	require.False(t, f.s.claimPublish(t.Context(), &task))
}

func TestPublishPreflightRateLimit(t *testing.T) {
	for _, method := range []string{"getChat", "getChatMember", "getMe"} {
		t.Run(method, func(t *testing.T) {
			f := newPublisher(t)
			ctx := t.Context()
			c := f.target("-201", false)
			require.NoError(t, f.s.SubmitTgPublish(ctx, 10, f.submit(c.ID)))
			post := f.step(c.ID)
			require.NoError(t, f.s.recordPublishForward(ctx, f.bot, f.forward(-202, post.PostID, 752)))
			require.Equal(t, 1, f.step(c.ID).SentVideos)
			original := f.reply
			f.reply = func(m string, p map[string]any) (int, string) {
				if m == method {
					return 429, publishLimitedResponse
				}
				if fmt.Sprint(p["chat_id"]) == "-202" {
					switch m {
					case "getChat":
						return 200, `{"ok":true,"result":{"id":-202,"type":"supergroup","title":"讨论组","linked_chat_id":-201,"permissions":{"can_send_videos":true}}}`
					case "getChatMember":
						return 200, fmt.Sprintf(`{"ok":true,"result":{"status":"member","user":{"id":%s}}}`, f.bot.BotID)
					}
				}
				return original(m, p)
			}
			limited := f.step(c.ID)
			assertPublishLimited(t, f, c, limited)
			require.Equal(t, post.PostID, limited.PostID)
			require.EqualValues(t, 752, limited.ReplyID)
			require.Equal(t, 1, limited.SentVideos)
			f.reply = original
			done := f.step(c.ID)
			require.Equal(t, "success", done.Status)
			require.Equal(t, f.items[3].FileID, f.payloads[len(f.payloads)-1]["video"])
			require.Equal(t, 1, strings.Count(strings.Join(f.calls, "/"), "sendMediaGroup"))
			require.Equal(t, 2, strings.Count(strings.Join(f.calls, "/"), "sendVideo"))
		})
	}
}

func TestPublishDocumentRateLimit(t *testing.T) {
	f := newPublisher(t)
	g := f.target("-203", false)
	require.NoError(t, f.s.db.Model(&f.items[3]).Updates(map[string]any{"kind": "document", "file_name": "video.mp4"}).Error)
	require.NoError(t, f.s.SubmitTgPublish(t.Context(), 10, f.submit(g.ID)))
	post := f.step(g.ID)
	require.Equal(t, 1, f.step(g.ID).SentVideos)
	f.send = func(method string, _ map[string]any) (int, string) {
		require.Equal(t, "getFile", method)
		return 429, publishLimitedResponse
	}
	limited := f.step(g.ID)
	assertPublishLimited(t, f, g, limited)
	require.Equal(t, 1, limited.SentVideos)
	require.Equal(t, post.PostID, limited.ReplyID)

	dir := t.TempDir()
	t.Setenv("VAULTDASH_TG_FILES_DIR", dir)
	path := filepath.Join(dir, mockToken, "documents", "file_123.mp4")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
	require.NoError(t, os.WriteFile(path, []byte("video 2"), 0600))
	f.send = func(method string, p map[string]any) (int, string) {
		require.Equal(t, "getFile", method)
		require.Equal(t, f.items[3].FileID, p["file_id"])
		return 200, fmt.Sprintf(`{"ok":true,"result":{"file_path":%q}}`, path)
	}
	transport := f.s.client.Transport
	f.s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(r.URL.Path, "/sendVideo") {
			return transport.RoundTrip(r)
		}
		file, _, err := r.FormFile("video")
		require.NoError(t, err)
		defer file.Close()
		data, err := io.ReadAll(file)
		require.NoError(t, err)
		require.Equal(t, "video 2", string(data))
		require.JSONEq(t, fmt.Sprintf(`{"allow_sending_without_reply":false,"message_id":%d}`, post.PostID), r.FormValue("reply_parameters"))
		return testTelegramReply(200, `{"ok":true,"result":{"message_id":902,"chat":{"id":-203}}}`)
	})
	done := f.step(g.ID)
	require.Equal(t, "success", done.Status)
	require.Equal(t, 2, done.SentVideos)
}
