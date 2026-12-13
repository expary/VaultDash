package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func queueDocument(t *testing.T, s *TgBotService, actor UploadActor, name string, share bool) uint {
	t.Helper()
	task, err := s.CreateTgUploadTask(t.Context(), actor, request.TgUploadReq{
		WarehouseID: actor.WarehouseID, RequestID: name, Title: name, Items: uploadItems(name+".txt", []byte(name)), AutoShare: &share,
	})
	require.NoError(t, err)
	_, err = s.UploadTgFileChunk(t.Context(), actor, request.TgUploadChunkReq{ID: task.ID, Position: 1}, strings.NewReader(name))
	require.NoError(t, err)
	require.NoError(t, s.ChangeTgUploadTask(t.Context(), actor, request.TgUploadAction{ID: task.ID}, "complete"))
	return task.ID
}

func TestParallelUploadsByBot(t *testing.T) {
	f := enableUploadFixture(t)
	s := f.s
	conn, err := s.db.DB()
	require.NoError(t, err)
	// SQLite 只允许一个并发写入者。网络请求期间数据库连接必须可供另一个 Bot 使用。
	conn.SetMaxOpenConns(1)
	const secondToken = "987654321:TEST_ONLY_abcdefghijklmnop"
	require.NoError(t, s.CreateTgBot(t.Context(), 10, request.TgBotInfo{SealedToken: seal(t, s, secondToken)}))
	var second model.TgBot
	require.NoError(t, s.db.Where("bot_id = ?", "987654321").Take(&second).Error)
	target := model.TgWarehouse{OwnerID: 10, BotRecordID: second.ID, Name: "B", ChatID: "-456", Enabled: true}
	require.NoError(t, s.db.Create(&target).Error)
	actorFor := func(w model.TgWarehouse) UploadActor {
		key := model.TgUploadKey{OwnerID: w.OwnerID, BotRecordID: w.BotRecordID, WarehouseID: w.ID, Name: w.Name, Digest: randomFileCode()}
		require.NoError(t, s.db.Create(&key).Error)
		return UploadActor{OwnerID: w.OwnerID, KeyID: key.ID, WarehouseID: w.ID}
	}
	a, b := actorFor(f.warehouse), actorFor(target)
	_, err = s.CreateTgUploadTask(t.Context(), a, request.TgUploadReq{WarehouseID: target.ID, Items: uploadItems("wrong.txt", []byte("x"))})
	require.ErrorIs(t, err, errUploadAccess)
	// B 未启用接收、也没有用户名。只有明确关闭自动分享才能在这种情况下入库。
	_, err = s.CreateTgUploadTask(t.Context(), b, request.TgUploadReq{WarehouseID: target.ID, Items: uploadItems("share.txt", []byte("x"))})
	require.ErrorContains(t, err, "自动分享")
	first := queueDocument(t, s, a, "A1", true)
	next := queueDocument(t, s, a, "A2", true)
	other := queueDocument(t, s, b, "B1", false)
	_, err = s.GetTgUploadTask(t.Context(), b, first)
	require.ErrorIs(t, err, errUploadAccess)

	started := make(chan string, 5)
	release := make(chan struct{})
	s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "http" || r.URL.Host != "127.0.0.1:8081" {
			return nil, fmt.Errorf("unexpected endpoint")
		}
		var chat, user int64
		switch path.Dir(r.URL.Path) {
		case "/bot" + mockToken:
			chat, user = -123, 123456789
		case "/bot" + secondToken:
			chat, user = -456, 987654321
		default:
			return nil, fmt.Errorf("unexpected bot")
		}
		switch path.Base(r.URL.Path) {
		case "getChat", "getChatMember":
			var params struct {
				ChatID int64 `json:"chat_id"`
				UserID int64 `json:"user_id"`
			}
			if json.NewDecoder(r.Body).Decode(&params) != nil || params.ChatID != chat {
				return nil, fmt.Errorf("wrong warehouse")
			}
			if path.Base(r.URL.Path) == "getChat" {
				return testTelegramReply(200, fmt.Sprintf(`{"ok":true,"result":{"id":%d,"type":"supergroup"}}`, chat))
			}
			if params.UserID != user {
				return nil, fmt.Errorf("wrong membership")
			}
			return testTelegramReply(200, fmt.Sprintf(`{"ok":true,"result":{"status":"administrator","user":{"id":%d}}}`, user))
		case "sendDocument":
			file, h, err := r.FormFile("document")
			if err != nil {
				return nil, err
			}
			defer file.Close()
			data, err := io.ReadAll(file)
			if err != nil || h.Filename != string(data)+".txt" || r.FormValue("chat_id") != fmt.Sprint(chat) || (chat == -456) != (string(data) == "B1") {
				return nil, fmt.Errorf("incorrect routing or contents")
			}
			started <- string(data)
			if string(data) == "A1" {
				select {
				case <-release:
				case <-r.Context().Done():
					return nil, r.Context().Err()
				}
			}
			return testTelegramReply(200, fmt.Sprintf(`{"ok":true,"result":{"message_id":%d,"chat":{"id":%d},"document":{"file_id":%q,"file_size":%d}}}`, data[1], chat, string(data), len(data)))
		default:
			t.Errorf("unexpected method %s", path.Base(r.URL.Path))
			return nil, fmt.Errorf("unexpected method")
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	done := make(chan struct{})
	go func() { defer close(done); s.RunUploadTasks(ctx) }()
	defer func() { cancel(); <-done }()
	receive := func() string {
		t.Helper()
		select {
		case name := <-started:
			return name
		case <-ctx.Done():
			t.Fatal("timed out waiting for upload")
			return ""
		}
	}
	require.ElementsMatch(t, []string{"A1", "B1"}, []string{receive(), receive()})
	success := func(actor UploadActor, id uint) {
		t.Helper()
		require.Eventually(t, func() bool { info, e := s.GetTgUploadTask(ctx, actor, id); return e == nil && info.Status == "success" }, 5*time.Second, 20*time.Millisecond)
	}
	success(b, other)
	info, err := s.GetTgUploadTask(ctx, b, other)
	require.NoError(t, err)
	require.NotZero(t, info.ResourceID)
	require.Empty(t, info.ShareURL)
	require.Empty(t, s.pendingUploads(ctx, maxUploadWorkers), "同一 Bot 后续任务必须等待当前任务完成")
	later := model.TgUploadTask{ID: next, BotRecordID: f.bot.ID, OwnerID: a.OwnerID}
	require.False(t, s.claimUpload(ctx, &later))
	close(release)
	require.Equal(t, "A2", receive())
	for _, id := range []uint{first, next} {
		success(a, id)
		info, err := s.GetTgUploadTask(ctx, a, id)
		require.NoError(t, err)
		require.Contains(t, info.ShareURL, "/demo_files_bot?start=R_")
	}
	require.Empty(t, started)
}

func TestUploadQueueRespectsRetryAndUnconfirmedReceipts(t *testing.T) {
	f := enableUploadFixture(t)
	s := f.s
	actor := UploadActor{OwnerID: f.bot.OwnerID, WarehouseID: f.warehouse.ID}
	first := queueDocument(t, s, actor, "first", true)
	next := queueDocument(t, s, actor, "second", true)
	ctx := t.Context()
	require.Empty(t, s.pendingUploads(ctx, 0))
	require.NoError(t, s.db.Model(&model.TgUploadTask{}).Where("id = ?", first).Update("next_at", time.Now().UTC().Add(time.Hour)).Error)
	require.Empty(t, s.pendingUploads(ctx, 4))
	require.NoError(t, s.db.Model(&model.TgUploadTask{}).Where("id = ?", first).Updates(map[string]any{"next_at": time.Now().UTC().Add(-time.Second), "pending_receipt": true, "status": "sending", "lease": "stale"}).Error)
	tasks := s.pendingUploads(ctx, 4)
	require.Len(t, tasks, 1)
	require.Equal(t, first, tasks[0].ID)
	other := tasks[0]
	require.True(t, s.claimUpload(ctx, &tasks[0]))
	require.False(t, s.claimUpload(ctx, &other))
	s.processUploadTask(ctx, tasks[0])
	info, err := s.GetTgUploadTask(ctx, actor, first)
	require.NoError(t, err)
	require.Equal(t, "uncertain", info.Status)
	require.Empty(t, f.calls)
	tasks = s.pendingUploads(ctx, 4)
	require.Len(t, tasks, 1)
	require.Equal(t, next, tasks[0].ID)
}
