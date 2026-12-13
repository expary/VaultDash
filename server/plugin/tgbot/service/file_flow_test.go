package service

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func (f *fileFixture) callback(update, user, message int64, data string) {
	f.t.Helper()
	var u fileUpdate
	raw := fmt.Sprintf(`{"update_id":%d,"callback_query":{"id":"button","data":%q,"from":{"id":%d},"message":{"message_id":%d,"chat":{"id":%d,"type":"private"}}}}`, update, data, user, message, user)
	require.NoError(f.t, json.Unmarshal([]byte(raw), &u))
	handled, err := f.s.handleFileDelivery(f.t.Context(), f.bot, f.cfg, mockToken, u)
	require.NoError(f.t, err)
	require.True(f.t, handled)
}

func (f *fileFixture) job() model.TgDelivery {
	f.t.Helper()
	var d model.TgDelivery
	require.NoError(f.t, f.s.db.Last(&d).Error)
	return d
}

func TestFileDeliveryPace(t *testing.T) {
	pace := make(fileDeliveryPace)
	now := time.Now().UTC()
	for i := 1; i <= 9; i++ {
		require.Empty(t, pace.blocked(now))
		require.Equal(t, now.Add(time.Second), pace.sent("900", 1, now))
		now = now.Add(time.Second)
	}
	// 同一相册可以跨过十条的边界，整组发完再暂停一次。
	require.Equal(t, now.Add(4*time.Second), pace.sent("900", 3, now))
	require.Equal(t, []string{"900"}, pace.blocked(now.Add(3999*time.Millisecond)))
	now = now.Add(4 * time.Second)
	require.Empty(t, pace.blocked(now))
	require.Equal(t, now.Add(time.Second), pace.sent("900", 9, now))
	now = now.Add(10 * time.Second)
	require.Empty(t, pace.blocked(now))
	require.Empty(t, pace)
	require.Equal(t, now.Add(time.Second), pace.sent("900", 1, now))
}

func TestFileDeliveryPaceAcrossShares(t *testing.T) {
	f := newFileFixture(t)
	first := f.makeSet(10)
	second, err := createDefaultShare(f.s.db, f.cfg, first.ResourceID)
	require.NoError(t, err)
	start := len(f.calls)
	f.start(101, 900, first.Code)
	f.start(102, 900, first.Code)
	f.start(103, 900, second.Code)
	f.start(104, 901, first.Code)
	require.Equal(t, []string{"sendMessage", "sendMessage"}, f.calls[start:])
	require.NoError(t, f.s.db.Model(&model.TgDelivery{}).Where("reserved = ?", true).UpdateColumn("next_at", time.Now().UTC().Add(-time.Second)).Error)
	pace := make(fileDeliveryPace)
	process := func() {
		t.Helper()
		require.NoError(t, f.s.processFileDeliveries(t.Context(), f.bot, f.cfg, mockToken, pace))
	}
	process()
	process()
	process()
	var jobs []model.TgDelivery
	require.NoError(t, f.s.db.Order("id").Find(&jobs).Error)
	require.Len(t, jobs, 3)
	require.Equal(t, "success", jobs[0].Status)
	require.Equal(t, "queued", jobs[1].Status)
	require.Equal(t, "success", jobs[2].Status)
	require.Equal(t, "901", jobs[2].UserID)
	pace.blocked(time.Now().UTC().Add(10 * time.Second))
	process()
	require.NoError(t, f.s.db.First(&jobs[1], jobs[1].ID).Error)
	require.Equal(t, "success", jobs[1].Status)
	require.Equal(t, 10, jobs[1].SentFiles)
}

func TestFileDeliveryRestAfterAlbum(t *testing.T) {
	f := newFileFixture(t)
	share := f.makeSet(11)
	f.start(101, 900, share.Code)
	before := time.Now().UTC()
	f.tick()
	job := f.job()
	require.Equal(t, 10, job.SentFiles)
	require.False(t, job.Waiting)
	require.False(t, job.NextAt.Before(before.Add(4*time.Second)))
	// 即使发送协程重建，也要等下一批的预约时间。
	require.NoError(t, f.s.processFileDeliveries(t.Context(), f.bot, f.cfg, mockToken, make(fileDeliveryPace)))
	require.Equal(t, 10, f.job().SentFiles)
	f.tick()
	require.Equal(t, 11, f.job().SentFiles)
	require.Equal(t, "success", f.job().Status)
}

func TestFilePagingRetryAndResume(t *testing.T) {
	f := newFileFixture(t)
	f.cfg.Mode = "page"
	f.cfg.MaxClaims = 1
	share := f.makeSet(20)
	f.start(50, 900, share.Code)
	f.reply = func(method string, _ map[string]any) (int, string) {
		if method == "sendMediaGroup" {
			return 429, `{"ok":false,"error_code":429,"parameters":{"retry_after":17}}`
		}
		return 0, ""
	}
	before := time.Now()
	f.tick()
	job := f.job()
	require.Equal(t, 0, job.SentCount)
	require.Equal(t, 1, job.Attempts)
	require.True(t, job.NextAt.After(before.Add(16*time.Second)))
	require.True(t, job.Reserved)
	f.reply = nil
	f.tick()
	job = f.job()
	require.Equal(t, 10, job.SentCount)
	require.True(t, job.Waiting)
	require.Equal(t, 0, job.Attempts)
	// 新服务仅凭数据库里的任务和密钥恢复，其他用户不能用转发的按钮续领。
	restored, err := NewTgBotService(f.s.db)
	require.NoError(t, err)
	restored.client.Transport = f.s.client.Transport
	f.s = restored
	next := fmt.Sprintf("out:next:%s:%d", share.Code, job.ID)
	f.callback(51, 901, job.NoticeID, next)
	f.callback(52, 900, job.NoticeID+1, next)
	require.True(t, f.job().Waiting)
	f.callback(53, 900, job.NoticeID, next)
	require.False(t, f.job().Waiting)
	f.tick()
	job = f.job()
	require.Equal(t, "success", job.Status)
	require.Equal(t, 20, job.SentFiles)
	require.False(t, job.Reserved)
	require.NoError(t, f.s.db.First(&share, share.ID).Error)
	require.Equal(t, 1, share.Claims)
	require.Equal(t, 0, share.Reserved)
}

func TestFileConfigAndOffsets(t *testing.T) {
	f := newFileFixture(t)
	s, ctx := f.s, t.Context()
	in := request.TgFileConfigReq{BotRecordID: f.bot.ID, DefaultWarehouseID: f.warehouse.ID, AdminIDs: []string{"700"}, Mode: "all", Enabled: true}
	f.reply = func(method string, _ map[string]any) (int, string) {
		if method == "getWebhookInfo" {
			return 200, `{"ok":true,"result":{"url":"https://example.org/hook"}}`
		}
		return 0, ""
	}
	_, err := s.UpdateTgFileConfig(ctx, 10, in)
	require.ErrorIs(t, err, errFileWebhook)
	cfg, err := s.GetTgFileConfig(ctx, 10, f.bot.ID)
	require.NoError(t, err)
	require.False(t, cfg.Enabled)
	f.reply = nil
	in.RequiredChatID = f.warehouse.ChatID
	_, err = s.UpdateTgFileConfig(ctx, 10, in)
	require.ErrorIs(t, err, errPolicy)
	in.RequiredChatID = ""
	cfg, err = s.UpdateTgFileConfig(ctx, 10, in)
	require.NoError(t, err)
	require.True(t, cfg.Enabled)
	require.Equal(t, f.bot.BotID, *cfg.ActiveBotID)
	require.NotNil(t, cfg.StartedAt)
	_, err = s.SyncTgBotGroups(ctx, 10, f.bot.ID)
	require.NoError(t, err)
	require.NotContains(t, f.calls, "getUpdates")
	require.NotContains(t, f.calls, "deleteWebhook")
	cfg.Lease = "local-test"
	require.NoError(t, s.db.Model(&cfg).UpdateColumns(map[string]any{"lease": cfg.Lease, "lease_until": time.Now().UTC().Add(time.Minute)}).Error)
	old := f.message(50, "/new 历史消息")
	old.Message.Date = cfg.StartedAt.Unix() - 10
	current := f.message(51, "/new 本次收录")
	messages := []json.RawMessage{}
	for _, u := range []fileUpdate{old, current, current} {
		raw, err := json.Marshal(u)
		require.NoError(t, err)
		messages = append(messages, raw)
	}
	require.NoError(t, s.processFileBatch(ctx, f.bot, &cfg, mockToken, messages))
	persisted, err := s.GetTgFileConfig(ctx, 10, f.bot.ID)
	require.NoError(t, err)
	require.EqualValues(t, 52, persisted.Offset)
	require.Equal(t, []string{"700"}, persisted.AdminIDs)
	var resources []model.TgResource
	require.NoError(t, s.db.Find(&resources).Error)
	require.Len(t, resources, 1)
	require.Equal(t, "本次收录", resources[0].Title)
	require.NoError(t, s.UpdateTgBot(ctx, 10, f.bot.ID, request.TgBotInfo{SealedToken: seal(t, s, mockToken+"_new")}))
	persisted, err = s.GetTgFileConfig(ctx, 10, f.bot.ID)
	require.NoError(t, err)
	require.False(t, persisted.Enabled)
	require.Nil(t, persisted.ActiveBotID)
	var active int64
	require.NoError(t, s.fileLease(ctx, cfg).Count(&active).Error)
	require.Zero(t, active)
}

func TestFileCatalogAndAccess(t *testing.T) {
	f := newFileFixture(t)
	f.cfg.Mode = "catalog"
	f.cfg.RequiredChatID = "-321"
	share := f.makeSet(12)
	db := f.s.db
	require.NoError(t, db.Model(&share).Update("expires_at", time.Now().Add(-time.Hour)).Error)
	f.start(51, 900, share.Code)
	require.Equal(t, errShareUnavailable.Error(), f.payloads[len(f.calls)-1]["text"])
	require.NoError(t, db.Model(&share).Updates(map[string]any{"expires_at": nil, "enabled": false}).Error)
	f.start(52, 900, share.Code)
	require.Equal(t, errShareUnavailable.Error(), f.payloads[len(f.calls)-1]["text"])
	require.NoError(t, db.Model(&share).Update("enabled", true).Error)
	f.reply = func(method string, _ map[string]any) (int, string) {
		if method == "getChatMember" {
			return 200, `{"ok":true,"result":{"status":"left","user":{"id":900}}}`
		}
		return 0, ""
	}
	f.start(53, 900, share.Code)
	require.Equal(t, errMemberRequired.Error(), f.payloads[len(f.calls)-1]["text"])
	f.reply = nil
	f.start(54, 900, share.Code)
	keys := f.payloads[len(f.calls)-1]["reply_markup"].(map[string]any)["inline_keyboard"].([]any)
	require.Len(t, keys, 9)
	var count int64
	require.NoError(t, db.Model(&model.TgDelivery{}).Count(&count).Error)
	require.Zero(t, count)
	f.callback(55, 900, 1200, "out:list:"+share.Code+":1")
	keys = f.payloads[len(f.calls)-1]["reply_markup"].(map[string]any)["inline_keyboard"].([]any)
	require.Len(t, keys, 5)
	pick := keys[0].([]any)[0].(map[string]any)["callback_data"].(string)
	f.callback(56, 900, 1200, pick)
	f.reply = func(method string, _ map[string]any) (int, string) {
		if method == "copyMessage" {
			return 400, `{"ok":false,"error_code":400}`
		}
		return 0, ""
	}
	f.tick()
	require.Equal(t, 1, f.job().SentFiles)
	require.Contains(t, f.calls, "sendVideo")
	for i, method := range f.calls {
		if method == "sendVideo" {
			require.Equal(t, "video-08", f.payloads[i]["video"])
			require.Len(t, f.payloads[i]["caption_entities"], 1)
		}
	}
}

// 单次相册的批量上限不影响整个合集，也不限制一次性分享能发出的文件数。
func TestFileLargeCollection(t *testing.T) {
	f := newFileFixture(t)
	f.cfg.MaxClaims = 1
	const size = 103
	share := f.makeSet(size)
	detail, err := f.s.GetTgResource(t.Context(), 10, share.ResourceID)
	require.NoError(t, err)
	require.Len(t, detail.Items, size)
	require.Len(t, detail.Shares, 1)
	require.Equal(t, size, detail.Resource.FileCount)
	f.start(110, 900, share.Code)
	for n := 0; n < size; n += 10 {
		f.tick()
	}
	count := 0
	for i, method := range f.calls {
		if method != "sendMediaGroup" {
			continue
		}
		group := f.payloads[i]["media"].([]any)
		require.Len(t, group, min(10, size-count))
		for _, entry := range group {
			require.Equal(t, fmt.Sprintf("video-%02d", count), entry.(map[string]any)["media"])
			count++
		}
	}
	require.Equal(t, size, count)
	require.Equal(t, size, f.job().SentFiles)
	require.Equal(t, "success", f.job().Status)
	require.NoError(t, f.s.db.First(&share, share.ID).Error)
	require.Equal(t, 1, share.Claims)
	require.Zero(t, share.Reserved)
}

func TestFileUnconfirmedReceiptAndResume(t *testing.T) {
	f := newFileFixture(t)
	f.cfg.MaxClaims = 1
	share := f.makeSet(12)
	f.start(50, 900, share.Code)
	f.tick()
	first := f.job()
	require.Equal(t, 10, first.SentCount)
	// 模拟 Telegram 可能已接收下一批，程序在本地进度提交之前退出。
	require.NoError(t, f.s.db.Model(&first).UpdateColumns(map[string]any{"pending_receipt": true, "status": "sending"}).Error)
	before := len(f.calls)
	f.tick()
	paused := f.job()
	require.True(t, paused.Waiting)
	require.False(t, paused.PendingReceipt)
	require.NotContains(t, f.calls[before:], "sendMediaGroup")
	require.Contains(t, f.payloads[len(f.calls)-1]["text"], "发送结果未确认")
	f.callback(51, 900, paused.NoticeID, fmt.Sprintf("out:next:%s:%d", share.Code, paused.ID))
	f.tick()
	require.Equal(t, "success", f.job().Status)
	require.Equal(t, 12, f.job().SentFiles)
}

func TestFileMixedIntakeAndRevokedWarehouse(t *testing.T) {
	f := newFileFixture(t)
	f.cfg.AdminIDs = []string{"700", "701"}
	f.intake(f.message(1, "/new 第一份"))
	other := f.message(2, "/new 第二份")
	other.Message.From.ID = 701
	f.intake(other)
	text := f.message(3, "章节说明")
	text.Message.Entities = json.RawMessage(`[{"type":"italic","offset":0,"length":4}]`)
	f.intake(text)
	file := f.message(4, "")
	file.Message.Document = &fileMedia{ID: "zip", Name: "课件.zip", Mime: "application/zip", Size: 1024}
	f.intake(file)
	other = f.message(5, "/cancel")
	other.Message.From.ID = 701
	f.intake(other)
	f.intake(f.message(6, "/done"))
	var r model.TgResource
	require.NoError(t, f.s.db.First(&r).Error)
	require.Equal(t, "第一份", r.Title)
	require.Equal(t, 1, r.FileCount)
	var items []model.TgResourceItem
	require.NoError(t, f.s.db.Order("position").Find(&items).Error)
	require.Len(t, items, 2)
	require.Equal(t, "text", items[0].Kind)
	require.JSONEq(t, string(text.Message.Entities), items[0].Entities)
	require.Equal(t, "document", items[1].Kind)
	require.Equal(t, "application/zip", items[1].MimeType)
	require.Equal(t, "课件.zip", items[1].FileName)
	var share model.TgShare
	require.NoError(t, f.s.db.First(&share).Error)
	f.start(40, 900, share.Code)
	f.reply = func(method string, _ map[string]any) (int, string) {
		if method == "getChatMember" {
			return 200, `{"ok":true,"result":{"status":"member","user":{"id":123456789}}}`
		}
		return 0, ""
	}
	require.ErrorIs(t, f.s.VerifyTgWarehouse(t.Context(), 10, f.warehouse.ID), errWarehouse)
	f.tick()
	require.Equal(t, "failed", f.job().Status)
	require.NotContains(t, f.calls, "copyMessage")
	require.NoError(t, f.s.db.First(&share, share.ID).Error)
	require.Zero(t, share.Reserved)
}

func TestReceiverExplainsConflictsWithoutChangingSubscriptions(t *testing.T) {
	f := newFileFixture(t)
	ctx := t.Context()
	in := request.TgFileConfigReq{BotRecordID: f.bot.ID, DefaultWarehouseID: f.warehouse.ID, Enabled: true, Mode: "all"}
	for _, test := range []struct {
		response string
		want     error
	}{
		{`{"url":"https://example.invalid/previous-service"}`, errFileWebhook},
		{`{"url":"","allowed_updates":["message"]}`, errFileSubscription},
		{`{"url":"","allowed_updates":["callback_query"]}`, errFileSubscription},
		{`{}`, errFileProbe},
	} {
		f.reply = func(method string, _ map[string]any) (int, string) {
			require.Equal(t, "getWebhookInfo", method)
			return 200, `{"ok":true,"result":` + test.response + "}"
		}
		_, err := f.s.UpdateTgFileConfig(ctx, 10, in)
		require.ErrorIs(t, err, test.want)
		require.NotContains(t, err.Error(), "example.invalid")
	}
	f.reply = nil
	other := model.TgFileConfig{OwnerID: 11, BotRecordID: 99, Enabled: true, ActiveBotID: &f.bot.BotID}
	require.NoError(t, f.s.db.Create(&other).Error)
	_, err := f.s.UpdateTgFileConfig(ctx, 10, in)
	require.ErrorIs(t, err, errFileReceiver)
	require.NotContains(t, f.calls, "deleteWebhook")
	require.NotContains(t, f.calls, "getUpdates")
	require.NoError(t, f.s.db.Delete(&other).Error)
	require.NoError(t, f.s.db.Exec("CREATE TRIGGER fail_config BEFORE INSERT ON telegram_file_configs BEGIN SELECT RAISE(ABORT, 'failed'); END").Error)
	_, err = f.s.UpdateTgFileConfig(ctx, 10, in)
	require.ErrorIs(t, err, errStorage)
}
