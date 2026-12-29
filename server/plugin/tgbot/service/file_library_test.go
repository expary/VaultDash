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
		require.Equal(t, "http", r.URL.Scheme)
		require.Equal(t, "127.0.0.1:8081", r.URL.Host)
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
			album := make([]map[string]any, len(data["media"].([]any)))
			for i := range album {
				album[i] = map[string]any{"message_id": 1000 + 10*len(f.calls) + i, "chat": map[string]any{"id": data["chat_id"]}}
			}
			value = album
		case "editMessageText":
			value = map[string]any{"message_id": data["message_id"]}
		case "answerCallbackQuery", "deleteMessages":
			value = true
		case "copyMessage": // 只返回 MessageId。
		case "sendMessage", "sendDocument", "sendVideo", "sendPhoto", "sendAudio", "sendVoice", "sendAnimation", "sendVideoNote":
			value = map[string]any{"message_id": 1000 + len(f.calls), "chat": map[string]any{"id": data["chat_id"]}}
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

func TestWarehouseOccupiesBotUntilUnbound(t *testing.T) {
	f := newFileFixture(t)
	s, ctx := f.s, t.Context()
	query := request.TgBotSearch{}
	query.Page, query.PageSize = 1, 10
	assertOccupied := func(owner uint, expected bool) {
		t.Helper()
		bots, _, err := s.GetTgBotList(ctx, owner, query)
		require.NoError(t, err)
		require.Len(t, bots, 1)
		require.Equal(t, expected, bots[0].Occupied)
	}
	assertOccupied(10, true)
	require.NoError(t, s.CreateTgBot(ctx, 11, request.TgBotInfo{SealedToken: seal(t, s, "1798223456:TEST_ONLY_abcdefghijklmnop")}))
	assertOccupied(11, false)
	other := request.TgWarehouseReq{BotRecordID: f.bot.ID, ChatID: "-456", Name: "另一个仓库", Enabled: true}
	require.ErrorIs(t, s.CreateTgWarehouse(ctx, 11, other), errMissing)
	require.ErrorIs(t, s.CreateTgWarehouse(ctx, 10, other), errBotOccupied)
	edit := request.TgWarehouseReq{ID: f.warehouse.ID, BotRecordID: f.bot.ID, ChatID: f.warehouse.ChatID, Name: "暂停使用"}
	require.NoError(t, s.UpdateTgWarehouse(ctx, 10, edit))
	assertOccupied(10, true)
	require.ErrorIs(t, s.CreateTgWarehouse(ctx, 10, other), errBotOccupied)
	require.Empty(t, f.calls, "已绑定的 Bot 不应为新仓库调用 Telegram")
	require.NoError(t, s.DeleteTgWarehouse(ctx, 10, f.warehouse.ID))
	assertOccupied(10, false)
	edit.ID = 0
	require.NoError(t, s.CreateTgWarehouse(ctx, 10, edit))
	assertOccupied(10, true)
}

func TestWarehouseRechecksBindingAfterVerification(t *testing.T) {
	f := newFileFixture(t)
	ctx := t.Context()
	require.NoError(t, f.s.DeleteTgWarehouse(ctx, 10, f.warehouse.ID))
	// 另一个请求在 Telegram 核验期间抢先完成了绑定。
	f.reply = func(method string, _ map[string]any) (int, string) {
		if method == "getChat" {
			first := model.TgWarehouse{OwnerID: 10, BotRecordID: f.bot.ID, ChatID: "-456", Name: "已绑定"}
			require.NoError(t, f.s.db.Create(&first).Error)
		}
		return 0, ""
	}
	err := f.s.CreateTgWarehouse(ctx, 10, request.TgWarehouseReq{BotRecordID: f.bot.ID, ChatID: "-123", Name: "第二次绑定"})
	require.ErrorIs(t, err, errBotOccupied)
	var warehouses []model.TgWarehouse
	require.NoError(t, f.s.db.Find(&warehouses).Error)
	require.Len(t, warehouses, 1)
	require.Equal(t, "-456", warehouses[0].ChatID)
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
	require.NoError(f.t, f.s.processFileDeliveries(f.t.Context(), f.bot, f.cfg, mockToken, make(fileDeliveryPace)))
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
	f.intake(f.message(60, "/append "+share.Code))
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

func (f *fileFixture) privateMessage(id, user int64, text string) fileUpdate {
	u := f.message(id, text)
	u.Message.Chat = groupChat{ID: user, Type: "private"}
	u.Message.From.ID = user
	return u
}

func TestFileAppendByShareCode(t *testing.T) {
	f := newFileFixture(t)
	first := f.makeSet(1)
	second, err := f.s.CreateTgShare(t.Context(), 10, request.TgShareReq{ResourceID: first.ResourceID, Enabled: true, MaxClaims: 3, Mode: "page"})
	require.NoError(t, err)
	last := func() any { return f.payloads[len(f.calls)-1]["text"] }
	require.Contains(t, last(), "分享 ID <code>"+first.Code+"</code>")
	f.intake(f.message(10, "/list"))
	require.NotContains(t, last(), second.Code)
	f.intake(f.privateMessage(11, 700, "/list"))
	require.Contains(t, last(), "/append "+second.Code)
	f.intake(f.privateMessage(12, 700, "/append@demo_files_bot "+second.Code))
	var draft model.TgFileDraft
	require.NoError(t, f.s.db.First(&draft).Error)
	require.Equal(t, first.ResourceID, draft.AppendTo)
	require.Equal(t, second.Code, draft.AppendCode)
	u := f.privateMessage(13, 700, "")
	u.Message.Document = &fileMedia{ID: "additional", Name: "追加.pdf", Size: 400}
	f.intake(u)
	f.cfg.AdminIDs = nil
	f.intake(f.privateMessage(14, 700, "/done"))
	require.Contains(t, last(), "没有上传管理权限")
	f.cfg.AdminIDs = []string{"700"}
	f.intake(f.privateMessage(15, 700, "/done"))
	require.Contains(t, last(), second.URL)
	require.NotContains(t, last(), first.Code)
	detail, err := f.s.GetTgResource(t.Context(), 10, first.ResourceID)
	require.NoError(t, err)
	require.Len(t, detail.Items, 2)
	require.Equal(t, "追加.pdf", detail.Items[1].FileName)
	require.Len(t, detail.Shares, 2)
	require.Equal(t, second.Code, detail.Shares[0].Code)
	require.Equal(t, 3, detail.Shares[0].MaxClaims)
	require.Zero(t, detail.Shares[0].Claims)
	require.Equal(t, first.Code, detail.Shares[1].Code)
}

func TestFileAppendAuthorization(t *testing.T) {
	f := newFileFixture(t)
	share := f.makeSet(1)
	cmd := "/append " + share.Code
	f.intake(f.privateMessage(10, 900, cmd))
	require.Contains(t, f.payloads[len(f.calls)-1]["text"], "没有上传管理权限")
	u := f.message(11, cmd)
	u.Message.From.ID = 900
	f.intake(u)
	for i, arg := range []string{"", "1", share.Code[2:], share.Code + " extra", randomFileCode()} {
		f.intake(f.privateMessage(int64(12+i), 700, "/append "+arg))
		require.Contains(t, f.payloads[len(f.calls)-1]["text"], "分享")
	}
	f.intake(f.message(18, "/append 1"))
	require.Contains(t, f.payloads[len(f.calls)-1]["text"], "start=")
	for _, foreign := range []model.TgShare{
		{OwnerID: 11, BotRecordID: f.bot.ID, ResourceID: share.ResourceID, Code: randomFileCode()},
		{OwnerID: 10, BotRecordID: f.bot.ID + 1, ResourceID: share.ResourceID, Code: randomFileCode()},
	} {
		require.NoError(t, f.s.db.Create(&foreign).Error)
		f.intake(f.privateMessage(20, 700, "/append "+foreign.Code))
	}
	other := model.TgWarehouse{OwnerID: 10, BotRecordID: f.bot.ID, ChatID: "-456", Enabled: true}
	require.NoError(t, f.s.db.Create(&other).Error)
	require.NoError(t, f.s.db.Model(&model.TgResource{}).Where("id = ?", share.ResourceID).Update("warehouse_id", other.ID).Error)
	f.intake(f.message(21, cmd))
	require.Contains(t, f.payloads[len(f.calls)-1]["text"], "此仓库")
	require.NoError(t, f.s.db.Model(&other).Update("enabled", false).Error)
	f.intake(f.privateMessage(22, 700, cmd))
	var count int64
	require.NoError(t, f.s.db.Model(&model.TgFileDraft{}).Count(&count).Error)
	require.Zero(t, count)
	require.NotContains(t, f.calls, "copyMessage")
}

func TestFileAppendShareRevocation(t *testing.T) {
	for _, action := range []string{"reset", "delete"} {
		t.Run(action, func(t *testing.T) {
			f := newFileFixture(t)
			share := f.makeSet(1)
			_, err := f.s.CreateTgShare(t.Context(), 10, request.TgShareReq{ResourceID: share.ResourceID, Enabled: true, Mode: "all"})
			require.NoError(t, err)
			f.intake(f.message(20, "/append "+share.Code))
			f.intake(f.message(21, "不应合并"))
			if action == "reset" {
				_, err = f.s.ResetTgShare(t.Context(), 10, share.ID)
			} else {
				err = f.s.DeleteTgShare(t.Context(), 10, share.ID)
			}
			require.NoError(t, err)
			f.intake(f.message(22, "/done"))
			require.Contains(t, f.payloads[len(f.calls)-1]["text"], "未合并")
			f.intake(f.message(23, "/cancel"))
			f.intake(f.message(24, "/append "+share.Code))
			require.Contains(t, f.payloads[len(f.calls)-1]["text"], "找不到")
			var count int64
			require.NoError(t, f.s.db.Model(&model.TgFileDraft{}).Count(&count).Error)
			require.Zero(t, count)
			detail, err := f.s.GetTgResource(t.Context(), 10, share.ResourceID)
			require.NoError(t, err)
			require.Len(t, detail.Items, 1)
		})
	}
}

func TestFileAppendDoesNotReopenSharing(t *testing.T) {
	f := newFileFixture(t)
	share := f.makeSet(1)
	require.NoError(t, f.s.db.Model(&share).Updates(map[string]any{"enabled": false, "expires_at": time.Now().Add(-time.Minute), "claims": 1, "max_claims": 1}).Error)
	require.NoError(t, f.s.db.Model(&model.TgResource{}).Where("id = ?", share.ResourceID).Update("status", "paused").Error)
	f.intake(f.message(10, "/append "+share.Code))
	f.intake(f.message(11, "新一集"))
	f.intake(f.message(12, "/done"))
	require.NotContains(t, f.payloads[len(f.calls)-1]["text"], "?start=")
	detail, err := f.s.GetTgResource(t.Context(), 10, share.ResourceID)
	require.NoError(t, err)
	require.Len(t, detail.Items, 2)
	require.Equal(t, "paused", detail.Resource.Status)
	require.False(t, detail.Shares[0].Enabled)
	require.Equal(t, 1, detail.Shares[0].Claims)
	f.start(13, 900, share.Code)
	require.Equal(t, errShareUnavailable.Error(), f.payloads[len(f.calls)-1]["text"])
}
