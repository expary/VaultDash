package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func TestFilePrivateGuideAndAccess(t *testing.T) {
	f := newFileFixture(t)
	f.cfg.AdminIDs = nil
	f.cfg.AutoCollect = true
	for i, tc := range []struct{ text, want string }{
		{"/start", "分享链接"}, {"/help@demo_files_bot", "分享链接"}, {"/id", "<code>700</code>"},
		{"/new 测试", "没有上传"}, {"/list", "没有上传"}, {"/restart", "命令不可用"}, {"你好", "分享链接"}, {"", "文件未保存"},
	} {
		u := f.message(int64(i+1), tc.text)
		u.Message.Chat = groupChat{ID: 700, Type: "private"}
		if tc.text == "" {
			u.Message.Document = &fileMedia{ID: "do-not-copy"}
		}
		handled, err := f.s.handleFileDelivery(t.Context(), f.bot, f.cfg, mockToken, u)
		require.NoError(t, err)
		require.False(t, handled)
		f.intake(u)
		require.Len(t, f.calls, i+1)
		require.Equal(t, "sendMessage", f.calls[i])
		require.Equal(t, "700", f.payloads[i]["chat_id"])
		require.Contains(t, f.payloads[i]["text"], tc.want)
		require.NotContains(t, f.payloads[i]["text"], "/list")
		require.Equal(t, map[string]any{"remove_keyboard": true}, f.payloads[i]["reply_markup"])
	}
	before := len(f.calls)
	f.intake(f.message(10, "/new"))
	f.intake(f.message(11, "你好"))
	u := f.message(12, "/help@another_bot")
	u.Message.Chat = groupChat{ID: 700, Type: "private"}
	f.intake(u)
	u.Message.Text, u.Message.From.IsBot = "/start", true
	f.intake(u)
	require.Len(t, f.calls, before)
	for _, record := range []any{&model.TgFileDraft{}, &model.TgResource{}, &model.TgResourceItem{}} {
		var count int64
		require.NoError(t, f.s.db.Model(record).Count(&count).Error)
		require.Zero(t, count)
	}
	f.cfg.AdminIDs, f.cfg.AutoCollect = []string{"700"}, false
	u.Message.From.IsBot = false
	f.intake(u)
	require.Contains(t, f.payloads[before]["text"], "/new")
	u.Message.Text, u.Message.Document = "", &fileMedia{ID: "manual-upload"}
	f.intake(u)
	require.Contains(t, f.payloads[before+1]["text"], "尚未收录")
}

func TestFileRecipientOnlyDelivery(t *testing.T) {
	f := newFileFixture(t)
	share := f.makeSet(2)
	f.cfg.AdminIDs = []string{}
	f.start(41, 901, share.Code)
	f.tick()
	job := f.job()
	require.Equal(t, "success", job.Status)
	require.Equal(t, 2, job.SentFiles)
	require.Equal(t, "901", job.UserID)
}

func TestFileReceiverCommandSync(t *testing.T) {
	for _, scenario := range []string{"sync", "conflict", "failed", "unchanged"} {
		t.Run(scenario, func(t *testing.T) {
			f := newFileFixture(t)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			cfg, err := f.s.UpdateTgFileConfig(ctx, 10, request.TgFileConfigReq{
				BotRecordID: f.bot.ID, DefaultWarehouseID: f.warehouse.ID, Enabled: true, Mode: "all", SyncCommands: scenario != "unchanged",
			})
			require.NoError(t, err)
			require.Empty(t, cfg.AdminIDs)
			require.NotContains(t, f.calls, "setMyCommands")
			cfg.Lease = "worker"
			require.NoError(t, f.s.db.Model(&cfg).UpdateColumns(map[string]any{"lease": cfg.Lease, "lease_until": time.Now().UTC().Add(time.Minute)}).Error)
			var polls int
			var scopes []string
			f.reply = func(method string, data map[string]any) (int, string) {
				switch method {
				case "getUpdates":
					polls++
					if scenario == "conflict" {
						return 409, `{"ok":false,"error_code":409}`
					}
					if polls == 3 {
						cancel()
					}
					if polls == 1 {
						u := f.message(123, "/start")
						u.Message.Chat = groupChat{ID: 700, Type: "private"}
						body, _ := json.Marshal(map[string]any{"ok": true, "result": []fileUpdate{u}})
						return 200, string(body)
					}
					return 200, `{"ok":true,"result":[]}`
				case "setMyCommands":
					require.Equal(t, 1, polls)
					scope := data["scope"].(map[string]any)["type"].(string)
					scopes = append(scopes, scope)
					if scenario == "failed" {
						return 429, `{"ok":false,"error_code":429}`
					}
					var commands []string
					for _, v := range data["commands"].([]any) {
						commands = append(commands, v.(map[string]any)["command"].(string))
					}
					if scope == "all_group_chats" {
						require.Equal(t, []string{"help"}, commands)
					} else {
						require.Equal(t, []string{"start", "help", "id"}, commands)
					}
					return 200, `{"ok":true,"result":true}`
				case "setChatMenuButton":
					require.Equal(t, map[string]any{"type": "commands"}, data["menu_button"])
					return 200, `{"ok":true,"result":true}`
				}
				return 0, ""
			}
			f.s.receiveFiles(ctx, cfg)
			stored, err := f.s.GetTgFileConfig(t.Context(), 10, f.bot.ID)
			require.NoError(t, err)
			if scenario == "conflict" {
				require.False(t, stored.Enabled)
				require.Equal(t, errFilePolling.Error(), stored.LastError)
				require.Empty(t, scopes)
				require.NotContains(t, f.calls, "sendMessage")
				return
			}
			require.Equal(t, "running", stored.Status)
			require.EqualValues(t, 124, stored.Offset)
			require.Contains(t, f.calls, "sendMessage")
			switch scenario {
			case "sync":
				require.Equal(t, []string{"default", "all_private_chats", "all_group_chats"}, scopes)
				require.Contains(t, f.calls, "setChatMenuButton")
				require.Equal(t, "synced", stored.CommandStatus)
			case "failed":
				require.Equal(t, "error", stored.CommandStatus)
			default:
				require.Empty(t, scopes)
				require.Empty(t, stored.CommandStatus)
			}
		})
	}
}
