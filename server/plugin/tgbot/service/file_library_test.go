package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

type fileFixture struct {
	t         *testing.T
	s         *TgBotService
	bot       model.TgBot
	cfg       model.TgFileConfig
	warehouse model.TgWarehouse
	calls     []string
	payloads  []map[string]any
	reply     func(string, map[string]any) (int, string)
}

func newFileFixture(t *testing.T) *fileFixture {
	t.Helper()
	s, id := groupStore(t)
	f := &fileFixture{t: t, s: s}
	require.NoError(t, s.db.First(&f.bot, id).Error)
	f.bot.Username = "demo_files_bot"
	require.NoError(t, s.db.Model(&f.bot).Update("username", f.bot.Username).Error)
	f.warehouse = model.TgWarehouse{OwnerID: 10, BotRecordID: id, Name: "资料", ChatID: "-123", Enabled: true}
	require.NoError(t, s.db.Create(&f.warehouse).Error)
	f.cfg = model.TgFileConfig{OwnerID: 10, BotRecordID: id, DefaultWarehouseID: f.warehouse.ID, AdminIDs: []string{"700"}, Enabled: true, Mode: "all", Status: "running", Protect: true}
	s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "https", r.URL.Scheme)
		require.Equal(t, "api.telegram.org", r.URL.Host)
		method := path.Base(r.URL.Path)
		var data map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&data))
		f.calls = append(f.calls, method)
		f.payloads = append(f.payloads, data)
		if f.reply != nil {
			code, body := f.reply(method, data)
			if code != 0 {
				return testTelegramReply(code, body)
			}
		}
		var value any = map[string]any{"message_id": 1000 + len(f.calls)}
		switch method {
		case "getWebhookInfo":
			value = map[string]any{"url": ""}
		case "getChat":
			value = map[string]any{"id": -123, "type": "supergroup", "title": "资料"}
		case "getChatMember":
			value = map[string]any{"user": map[string]any{"id": data["user_id"]}, "status": "administrator"}
		case "getChatMemberCount":
			value = 7
		case "sendMediaGroup":
			value = make([]map[string]any, len(data["media"].([]any)))
		case "editMessageText":
			value = map[string]any{"message_id": data["message_id"]}
		case "answerCallbackQuery":
			value = true
		case "sendMessage", "copyMessage", "sendDocument", "sendVideo", "sendPhoto", "sendAudio":
		default:
			t.Fatalf("unexpected method %s", method)
		}
		b, _ := json.Marshal(map[string]any{"ok": true, "result": value})
		return testTelegramReply(200, string(b))
	})
	return f
}

func (f *fileFixture) message(id int64, body string) fileUpdate {
	u := fileUpdate{UpdateID: id, Message: &fileMessage{ID: id, Text: body, Date: time.Now().Unix(), From: fileUser{ID: 700}, Chat: groupChat{ID: -123, Type: "supergroup"}}}
	return u
}

func (f *fileFixture) intake(u fileUpdate) {
	f.t.Helper()
	require.NoError(f.t, f.s.handleFileIntake(f.t.Context(), f.bot, f.cfg, mockToken, u))
}

func (f *fileFixture) start(id, user int64, code string) {
	f.t.Helper()
	u := f.message(id, "/start "+code)
	u.Message.Chat = groupChat{Type: "private", ID: user}
	u.Message.From.ID = user
	handled, err := f.s.handleFileDelivery(f.t.Context(), f.bot, f.cfg, mockToken, u)
	require.NoError(f.t, err)
	require.True(f.t, handled)
}

func (f *fileFixture) tick() {
	f.t.Helper()
	require.NoError(f.t, f.s.db.Model(&model.TgDelivery{}).Where("reserved = ? AND waiting = ?", true, false).UpdateColumn("next_at", time.Now().UTC().Add(-time.Second)).Error)
	require.NoError(f.t, f.s.processFileDeliveries(f.t.Context(), f.bot, f.cfg, mockToken))
}

func (f *fileFixture) makeSet(count int) model.TgShare {
	f.t.Helper()
	f.intake(f.message(1, "/new 基础课程"))
	for n := 0; n < count; n++ {
		u := f.message(int64(n+2), "")
		u.Message.Album = fmt.Sprint(1 + n/10)
		u.Message.Video = &fileMedia{ID: fmt.Sprintf("video-%02d", n), Name: fmt.Sprintf("%02d.mp4", n), Size: int64(n + 1)}
		u.Message.Caption = "简介"
		u.Message.CaptionEntities = json.RawMessage(`[{"type":"bold","offset":0,"length":2}]`)
		f.intake(u)
		f.intake(u)
	}
	f.intake(f.message(int64(count+2), "/done"))
	var share model.TgShare
	require.NoError(f.t, f.s.db.First(&share).Error)
	return share
}

func TestFileSetEndToEnd(t *testing.T) {
	f := newFileFixture(t)
	s, ctx := f.s, t.Context()
	f.cfg.MaxClaims = 1
	share := f.makeSet(20)
	require.True(t, fileShareCode.MatchString(share.Code))
	require.Equal(t, []string{"getChat", "getChatMember", "sendMessage", "getChat", "getChatMember", "editMessageText"}, f.calls)
	require.Contains(t, f.payloads[len(f.calls)-1]["text"], "https://t.me/demo_files_bot?start="+share.Code)
	detail, err := s.GetTgResource(ctx, 10, share.ResourceID)
	require.NoError(t, err)
	require.Len(t, detail.Items, 20)
	require.Len(t, detail.Shares, 1)
	require.Equal(t, 20, detail.Resource.FileCount)
	require.EqualValues(t, 210, detail.Resource.TotalSize)
	require.Equal(t, "资料", detail.Resource.WarehouseName)
	b, _ := json.Marshal(detail)
	for _, secret := range []string{"ownerId", "messageId", "fileId", "sourceChatId", "chatId", "video-00", mockToken} {
		require.NotContains(t, string(b), secret)
	}
	_, err = s.GetTgResource(ctx, 11, share.ResourceID)
	require.Error(t, err)
	f.start(100, 900, share.Code)
	f.start(100, 900, share.Code)
	f.start(101, 900, share.Code)
	f.start(102, 901, share.Code)
	var jobs []model.TgDelivery
	require.NoError(t, s.db.Find(&jobs).Error)
	require.Len(t, jobs, 1)
	f.tick()
	f.tick()
	var job model.TgDelivery
	require.NoError(t, s.db.First(&job).Error)
	require.Equal(t, "success", job.Status)
	require.Equal(t, 20, job.SentCount)
	require.Equal(t, 20, job.SentFiles)
	var files []string
	for i, call := range f.calls {
		if call == "sendMediaGroup" {
			data := f.payloads[i]
			require.Equal(t, true, data["protect_content"])
			require.EqualValues(t, 900, data["chat_id"])
			media := data["media"].([]any)
			require.Len(t, media, 10)
			for _, raw := range media {
				item := raw.(map[string]any)
				files = append(files, item["media"].(string))
				require.Equal(t, "简介", item["caption"])
				require.Len(t, item["caption_entities"], 1)
			}
		}
	}
	require.Len(t, files, 20)
	for i, file := range files {
		require.Equal(t, fmt.Sprintf("video-%02d", i), file)
	}
	require.NoError(t, s.db.First(&share, share.ID).Error)
	require.Equal(t, 1, share.Claims)
	require.Zero(t, share.Reserved)
	f.start(103, 902, share.Code)
	var count int64
	require.NoError(t, s.db.Model(&model.TgDelivery{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
	var q request.TgFileSearch
	q.Page, q.PageSize = 1, 10
	resources, total, err := s.GetTgResourceList(ctx, 10, q)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.EqualValues(t, 1, resources[0].Claims)
	warehouses, _, err := s.GetTgWarehouseList(ctx, 10, q)
	require.NoError(t, err)
	require.Equal(t, 20, warehouses[0].FileCount)
	q.Keyword = "课程"
	q.Status = "exhausted"
	shares, _, err := s.GetTgShareList(ctx, 10, q)
	require.NoError(t, err)
	require.Len(t, shares, 1)
	require.Equal(t, "基础课程", shares[0].ResourceTitle)
	require.NotEmpty(t, shares[0].URL)
	q.Status = "success"
	deliveries, _, err := s.GetTgDeliveryList(ctx, 10, q)
	require.NoError(t, err)
	require.Len(t, deliveries, 1)
	require.Equal(t, share.Code, deliveries[0].ShareCode)
	_, total, err = s.GetTgDeliveryList(ctx, 11, q)
	require.NoError(t, err)
	require.Zero(t, total)
}

func TestFileEditIsolationAndRevocation(t *testing.T) {
	f := newFileFixture(t)
	s, ctx := f.s, t.Context()
	share := f.makeSet(3)
	d, err := s.GetTgResource(ctx, 10, share.ResourceID)
	require.NoError(t, err)
	edit := request.UpdateTgResourceReq{ID: share.ResourceID, Title: "已调整", Status: "ready", UpdatedAt: &d.Resource.UpdatedAt, ItemIDs: []uint{d.Items[2].ID, d.Items[0].ID}}
	require.Error(t, s.UpdateTgResource(ctx, 11, edit))
	require.NoError(t, s.UpdateTgResource(ctx, 10, edit))
	require.ErrorIs(t, s.UpdateTgResource(ctx, 10, edit), errStale)
	d, err = s.GetTgResource(ctx, 10, share.ResourceID)
	require.NoError(t, err)
	require.Len(t, d.Items, 2)
	require.Equal(t, "02.mp4", d.Items[0].FileName)
	require.EqualValues(t, 4, d.Resource.TotalSize)
	f.intake(f.message(60, fmt.Sprintf("/append %d", share.ResourceID)))
	f.intake(f.message(61, "下一章"))
	f.intake(f.message(62, "/done"))
	require.ErrorIs(t, s.UpdateTgResource(ctx, 10, edit), errStale)
	d, err = s.GetTgResource(ctx, 10, share.ResourceID)
	require.NoError(t, err)
	require.Len(t, d.Items, 3)
	require.Equal(t, "下一章", d.Items[2].Text)
	require.Equal(t, share.Code, d.Shares[0].Code)
	require.Error(t, s.DeleteTgBot(ctx, 10, f.bot.ID))
	require.Error(t, s.DeleteTgWarehouse(ctx, 10, f.warehouse.ID))
	f.start(75, 901, share.Code)
	_, err = s.ResetTgShare(ctx, 11, share.ID)
	require.Error(t, err)
	replacement, err := s.ResetTgShare(ctx, 10, share.ID)
	require.NoError(t, err)
	require.NotEqual(t, share.Code, replacement.Code)
	f.tick()
	var job model.TgDelivery
	require.NoError(t, s.db.First(&job).Error)
	require.Equal(t, "failed", job.Status)
	require.Error(t, s.DeleteTgShare(ctx, 11, share.ID))
	require.Error(t, s.DeleteTgResource(ctx, 11, share.ResourceID))
	require.NoError(t, s.DeleteTgResource(ctx, 10, share.ResourceID))
	require.NoError(t, s.DeleteTgWarehouse(ctx, 10, f.warehouse.ID))
	require.NoError(t, s.DeleteTgBot(ctx, 10, f.bot.ID))
	require.NotContains(t, f.calls, "deleteMessage")
}

func TestFileIntakePrivateAndAutomatic(t *testing.T) {
	f := newFileFixture(t)
	s, ctx := f.s, t.Context()
	f.cfg.AutoCollect = true
	m := f.message(1, "/new test")
	m.Message.From.ID = 701
	f.intake(m)
	require.Empty(t, f.calls)
	m = f.message(2, "")
	m.Message.Document = &fileMedia{ID: "original", Name: "商品清单.zip", Mime: "application/zip", Size: 200}
	m.Message.Chat = groupChat{ID: 700, Type: "private"}
	f.intake(m)
	var item model.TgResourceItem
	require.NoError(t, s.db.First(&item).Error)
	require.Equal(t, "-123", item.ChatID)
	require.Equal(t, "700", item.SourceChatID)
	require.NotEqual(t, item.MessageID, item.SourceMessageID)
	require.Equal(t, "商品清单.zip", item.FileName)
	f.reply = func(method string, _ map[string]any) (int, string) {
		if method == "getChat" {
			return 200, `{"ok":true,"result":{"id":-123,"type":"supergroup","username":"publicgroup"}}`
		}
		return 0, ""
	}
	m.Message.ID = 3
	f.intake(m)
	require.Equal(t, 1, strings.Count(strings.Join(f.calls, "/"), "copyMessage"))
	require.NoError(t, s.db.First(&f.warehouse, f.warehouse.ID).Error)
	require.False(t, f.warehouse.Enabled)
	f.reply = nil
	require.NoError(t, s.UpdateTgWarehouse(ctx, 10, request.TgWarehouseReq{ID: f.warehouse.ID, BotRecordID: f.bot.ID, ChatID: f.warehouse.ChatID, Name: f.warehouse.Name, Enabled: true}))
	for n := 0; n < 3; n++ {
		u := f.message(int64(5+n), "")
		u.Message.Album = "2345"
		u.Message.Photo = []fileMedia{{ID: "thumbnail"}, {ID: "full"}}
		f.intake(u)
	}
	require.NoError(t, s.db.Model(&model.TgFileDraft{}).Where("album = ?", "group-2345").UpdateColumn("updated_at", time.Now().Add(-5*time.Second)).Error)
	require.NoError(t, s.flushFileIntake(ctx, f.bot, f.cfg, mockToken))
	var sets []model.TgResource
	require.NoError(t, s.db.Where("status = ?", "ready").Find(&sets).Error)
	require.Len(t, sets, 2)
	require.Equal(t, 3, sets[1].FileCount)
}
