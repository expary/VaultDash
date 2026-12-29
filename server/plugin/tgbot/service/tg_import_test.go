package service

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

const importPhoto = `{"ok":true,"result":{"message_id":9001,"chat":{"id":-123,"type":"supergroup"},"media_group_id":"temporary","photo":[{"file_id":"managed-photo","file_unique_id":"photo-key","file_size":12,"width":12,"height":12}]}}`
const importVideo = `{"ok":true,"result":{"message_id":9002,"chat":{"id":-123,"type":"supergroup"},"video":{"file_id":"managed-video","file_unique_id":"video-key","file_size":34,"file_name":"clip.mp4","mime_type":"video/mp4","duration":3}}}`
const deletedImport = `{"ok":true,"result":true}`

func importFixture(t *testing.T) (*fileFixture, UploadActor, request.TgImportMessagesReq) {
	t.Helper()
	f := enableUploadFixture(t)
	actor := UploadActor{OwnerID: f.bot.OwnerID, WarehouseID: f.warehouse.ID}
	input := request.TgImportMessagesReq{WarehouseID: f.warehouse.ID, RequestID: "external-album-001", Title: "外部上传相册", Messages: []request.TgImportMessageReq{{MessageID: 701}}}
	f.reply = func(method string, p map[string]any) (int, string) {
		switch method {
		case "forwardMessage":
			require.Equal(t, f.warehouse.ChatID, p["chat_id"])
			require.Equal(t, f.warehouse.ChatID, p["from_chat_id"])
			if p["message_id"] == float64(701) {
				return 200, importPhoto
			}
			require.EqualValues(t, 702, p["message_id"])
			return 200, importVideo
		case "deleteMessage":
			require.Equal(t, f.warehouse.ChatID, p["chat_id"])
			require.Contains(t, []float64{9001, 9002}, p["message_id"])
			return 200, deletedImport
		case "deleteMessages":
			require.Equal(t, f.warehouse.ChatID, p["chat_id"])
			require.Equal(t, []any{float64(9001)}, p["message_ids"])
			return 200, deletedImport
		}
		return 0, ""
	}
	return f, actor, input
}

func TestImportTgMessagesKeepsAlbumAndIsIdempotent(t *testing.T) {
	f, actor, input := importFixture(t)
	input.Messages = []request.TgImportMessageReq{{MessageID: 701, MediaGroupID: "source-album"}, {MessageID: 702, MediaGroupID: "source-album"}}
	result, err := f.s.ImportTgMessages(t.Context(), actor, input)
	require.NoError(t, err)
	require.NotZero(t, result.ResourceID)
	require.Equal(t, 2, result.FileCount)
	require.EqualValues(t, 46, result.TotalSize)
	require.NotEmpty(t, result.ShareURL)
	var items []model.TgResourceItem
	require.NoError(t, f.s.db.Where("resource_id = ?", result.ResourceID).Order("position").Find(&items).Error)
	require.Len(t, items, 2)
	for i, item := range items {
		require.Equal(t, []string{"photo", "video"}[i], item.Kind)
		require.Equal(t, "managed-"+item.Kind, item.FileID)
		require.Equal(t, "source-album", item.MediaGroupID)
		require.Equal(t, int64(701+i), item.SourceMessageID)
		require.Zero(t, item.MessageID)
		require.EqualValues(t, 9001+i, f.payloads[3+i*2]["message_id"])
	}
	_, err = createDefaultShare(f.s.db, f.cfg, result.ResourceID)
	require.NoError(t, err)
	second, err := f.s.ImportTgMessages(t.Context(), actor, input)
	require.NoError(t, err)
	require.Equal(t, result, second)
	var task model.TgImportTask
	require.NoError(t, f.s.db.First(&task).Error)
	reset, err := f.s.ResetTgShare(t.Context(), actor.OwnerID, task.ShareID)
	require.NoError(t, err)
	second, err = f.s.ImportTgMessages(t.Context(), actor, input)
	require.NoError(t, err)
	require.Equal(t, reset.URL, second.ShareURL)
	checkLink := func(want string) {
		t.Helper()
		again, err := f.s.ImportTgMessages(t.Context(), actor, input)
		require.NoError(t, err)
		require.Equal(t, result.ResourceID, again.ResourceID)
		require.Equal(t, want, again.ShareURL)
	}
	share := model.TgShare{ID: task.ShareID}
	require.NoError(t, f.s.db.Model(&share).Updates(map[string]any{"max_claims": 1, "claims": 1}).Error)
	checkLink("")
	require.NoError(t, f.s.db.Model(&share).Update("max_claims", 0).Error)
	checkLink(reset.URL)
	resource := model.TgResource{ID: result.ResourceID}
	require.NoError(t, f.s.db.Model(&resource).Update("status", "paused").Error)
	checkLink("")
	require.NoError(t, f.s.db.Model(&resource).Update("status", "ready").Error)
	checkLink(reset.URL)
	require.NoError(t, f.s.db.Model(&share).Update("enabled", false).Error)
	checkLink("")
	input.Messages[0].MessageID = 703
	_, err = f.s.ImportTgMessages(t.Context(), actor, input)
	require.ErrorContains(t, err, "清单")
	require.Equal(t, []string{"getChat", "getChatMember", "forwardMessage", "deleteMessage", "forwardMessage", "deleteMessage"}, f.calls)
}

func TestImportFailureCanResumeFromStoredMedia(t *testing.T) {
	f, a, in := importFixture(t)
	auto := false
	in.AutoShare = &auto
	db := f.s.db
	require.NoError(t, db.Exec(`CREATE TRIGGER fail_resource BEFORE INSERT ON telegram_resources BEGIN SELECT RAISE(ABORT, 'test write failure'); END`).Error)
	_, err := f.s.ImportTgMessages(t.Context(), a, in)
	require.ErrorIs(t, err, errStorage)
	var task model.TgImportTask
	require.NoError(t, db.First(&task).Error)
	require.Equal(t, "failed", task.Status)
	require.Empty(t, task.Lease)
	require.Zero(t, task.PendingMessageID)
	require.NoError(t, db.Exec("DROP TRIGGER fail_resource").Error)
	result, err := f.s.ImportTgMessages(t.Context(), a, in)
	require.NoError(t, err)
	require.Empty(t, result.ShareURL)
	require.Equal(t, []string{"getChat", "getChatMember", "forwardMessage", "deleteMessage", "getChat", "getChatMember"}, f.calls)
	var item model.TgResourceItem
	require.NoError(t, db.First(&item).Error)
	require.Empty(t, item.MediaGroupID)
	require.Equal(t, "managed-photo", item.FileID)
	_, err = createDefaultShare(db, f.cfg, result.ResourceID)
	require.NoError(t, err)
	repeat, err := f.s.ImportTgMessages(t.Context(), a, in)
	require.NoError(t, err)
	require.Equal(t, result, repeat)
	var count int64
	require.NoError(t, db.Model(&model.TgImportItem{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestImportCleanupRateLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, a, in := importFixture(t)
		normal := f.reply
		f.reply = func(method string, p map[string]any) (int, string) {
			if method == "deleteMessage" {
				return 429, `{"ok":false,"error_code":429,"parameters":{"retry_after":45}}`
			}
			return normal(method, p)
		}
		_, err := f.s.ImportTgMessages(t.Context(), a, in)
		require.ErrorIs(t, err, telegramRateLimit(45))
		var task model.TgImportTask
		require.NoError(t, f.s.db.First(&task).Error)
		require.EqualValues(t, 9001, task.PendingMessageID)
		require.Equal(t, 45*time.Second, time.Until(*task.NextAt))
		f.reply = normal
		time.Sleep(44 * time.Second)
		_, err = f.s.ImportTgMessages(t.Context(), a, in)
		require.ErrorIs(t, err, errImportBusy)
		time.Sleep(time.Second)
		result, err := f.s.ImportTgMessages(t.Context(), a, in)
		require.NoError(t, err)
		require.NotZero(t, result.ResourceID)
		require.Equal(t, []string{"getChat", "getChatMember", "forwardMessage", "deleteMessage", "deleteMessages", "getChat", "getChatMember"}, f.calls)
	})
}

func TestImportResumeAfterScheduledTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, actor, in := importFixture(t)
		ctx, db := t.Context(), f.s.db
		require.NoError(t, db.Create(&model.TgPublishCategory{OwnerID: actor.OwnerID, BotRecordID: f.bot.ID, Name: "旅行"}).Error)
		in.Categories, in.AutoPublish = []string{"旅行"}, true
		at := time.Now().UTC().Add(30 * time.Second)
		in.ScheduledAt = &at
		normal := f.reply
		f.reply = func(method string, p map[string]any) (int, string) {
			if method == "deleteMessage" {
				return 429, retryIn45
			}
			return normal(method, p)
		}
		_, err := f.s.ImportTgMessages(ctx, actor, in)
		require.ErrorIs(t, err, telegramRateLimit(45))
		f.reply = normal
		time.Sleep(46 * time.Second)
		f.s.cleanupImportCopy(ctx)

		other := in
		other.RequestID = "new-expired"
		_, err = f.s.ImportTgMessages(ctx, actor, other)
		require.ErrorContains(t, err, "未来时间")
		changed := in
		later := at.Add(time.Hour)
		changed.ScheduledAt = &later
		_, err = f.s.ImportTgMessages(ctx, actor, changed)
		require.ErrorContains(t, err, "清单")

		res, err := f.s.ImportTgMessages(ctx, actor, in)
		require.NoError(t, err)
		require.NotZero(t, res.ResourceID)
		again, err := f.s.ImportTgMessages(ctx, actor, in)
		require.NoError(t, err)
		require.Equal(t, res, again)
		require.Equal(t, []string{"getChat", "getChatMember", "forwardMessage", "deleteMessage", "deleteMessages", "getChat", "getChatMember"}, f.calls)
	})
}

func TestImportCleanupAfterRestartAndConcurrentRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, a, in := importFixture(t)
		ctx, db := t.Context(), f.s.db
		normal := f.reply
		f.reply = func(method string, p map[string]any) (int, string) {
			if method == "deleteMessage" {
				return 500, `{"ok":false,"error_code":500}`
			}
			return normal(method, p)
		}
		_, err := f.s.ImportTgMessages(ctx, a, in)
		require.ErrorIs(t, err, errImportCleanup)
		restarted, err := NewTgBotService(db)
		require.NoError(t, err)
		restarted.client.Transport = f.s.client.Transport
		f.calls = nil
		f.reply = func(method string, p map[string]any) (int, string) {
			require.Equal(t, "deleteMessages", method)
			_, err := f.s.ImportTgMessages(ctx, a, in)
			require.ErrorIs(t, err, errImportBusy)
			return normal(method, p)
		}
		time.Sleep(29 * time.Second)
		restarted.cleanupImportCopy(ctx)
		require.Empty(t, f.calls)
		time.Sleep(time.Second)
		restarted.cleanupImportCopy(ctx)
		restarted.cleanupImportCopy(ctx)
		require.Equal(t, []string{"deleteMessages"}, f.calls)
		var task model.TgImportTask
		require.NoError(t, db.First(&task).Error)
		require.Zero(t, task.PendingMessageID)
		require.Empty(t, task.Lease)
		require.Zero(t, task.ResourceID)
		f.reply = normal
		result, err := restarted.ImportTgMessages(ctx, a, in)
		require.NoError(t, err)
		require.NotZero(t, result.ResourceID)
		require.NotContains(t, f.calls, "forwardMessage")
	})
}

func TestImportRejectsInvalidMediaAndCleansOnlyVerifiedCopy(t *testing.T) {
	f, a, in := importFixture(t)
	for i, tc := range []struct {
		response string
		status   int
		cleanup  bool
	}{
		{`{"ok":true,"result":{"message_id":9001,"chat":{"id":-123},"text":"no media"}}`, 200, true},
		{`{"ok":false,"error_code":400}`, 400, false},
		{`{"ok":true,"result":{"message_id":9001,"chat":{"id":-456}}}`, 200, false},
		{`{"ok":true,"result":{"message_id":701,"chat":{"id":-123}}}`, 200, false},
		{`{"ok":true,"result":{"message_id":702,"chat":{"id":-123}}}`, 200, false},
	} {
		f.calls = nil
		in.RequestID = fmt.Sprint("reject-", i)
		in.Messages = []request.TgImportMessageReq{{MessageID: 701}, {MessageID: 702}}
		f.reply = func(method string, p map[string]any) (int, string) {
			if method == "forwardMessage" {
				return tc.status, tc.response
			}
			if method == "deleteMessage" {
				require.True(t, tc.cleanup)
				require.EqualValues(t, 9001, p["message_id"])
				return 200, deletedImport
			}
			return 0, ""
		}
		_, err := f.s.ImportTgMessages(t.Context(), a, in)
		require.Error(t, err)
		require.Equal(t, tc.cleanup, f.calls[len(f.calls)-1] == "deleteMessage")
	}
	f.calls = nil
	in.Messages[1] = in.Messages[0]
	_, err := f.s.ImportTgMessages(t.Context(), a, in)
	require.ErrorContains(t, err, "不重复")
	require.Empty(t, f.calls)
}

func TestImportDisconnectCleansVerifiedCopy(t *testing.T) {
	f, a, in := importFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	normal := f.reply
	f.reply = func(method string, p map[string]any) (int, string) {
		if method == "forwardMessage" {
			cancel()
		}
		return normal(method, p)
	}
	_, err := f.s.ImportTgMessages(ctx, a, in)
	require.Error(t, err)
	require.Equal(t, "deleteMessage", f.calls[len(f.calls)-1])
	var task model.TgImportTask
	require.NoError(t, f.s.db.First(&task).Error)
	require.Equal(t, "failed", task.Status)
	require.Zero(t, task.PendingMessageID)
}

func TestImportUnconfirmedForwardStopsAutomaticRetry(t *testing.T) {
	f, a, in := importFixture(t)
	in.Messages = append(in.Messages, request.TgImportMessageReq{MessageID: 702})
	normal := f.reply
	f.reply = func(method string, p map[string]any) (int, string) {
		if method == "forwardMessage" && p["message_id"] == float64(702) {
			return 500, `{"ok":false,"error_code":500}`
		}
		return normal(method, p)
	}
	_, err := f.s.ImportTgMessages(t.Context(), a, in)
	require.ErrorIs(t, err, errImportReceipt)
	require.ErrorContains(t, err, "原消息编号 702")
	require.ErrorContains(t, err, "confirmForward=2")
	require.Equal(t, []string{"getChat", "getChatMember", "forwardMessage", "deleteMessage", "forwardMessage"}, f.calls)
	f.calls = nil
	f.s.cleanupImportCopy(t.Context())
	_, err = f.s.ImportTgMessages(t.Context(), a, in)
	require.ErrorIs(t, err, errImportReceipt)
	require.Empty(t, f.calls, "未知编号不能删除，未核对不能再转发")

	// 同一条原件再次丢失回执，不能复用上一次的核对编号。
	in.ConfirmForward = 2
	changed := in
	changed.Title += "已修改"
	_, err = f.s.ImportTgMessages(t.Context(), a, changed)
	require.ErrorContains(t, err, "清单")
	require.Empty(t, f.calls)
	var stale model.TgImportTask
	require.NoError(t, f.s.db.First(&stale).Error)
	_, err = f.s.ImportTgMessages(t.Context(), a, in)
	require.ErrorContains(t, err, "confirmForward=3")
	require.Equal(t, []string{"getChat", "getChatMember", "forwardMessage"}, f.calls)
	require.False(t, claimImport(f.s.db, &stale))
	f.reply, f.calls = normal, nil
	_, err = f.s.ImportTgMessages(t.Context(), a, in)
	require.ErrorContains(t, err, "confirmForward=3")
	require.Empty(t, f.calls)

	in.ConfirmForward = 3
	result, err := f.s.ImportTgMessages(t.Context(), a, in)
	require.NoError(t, err)
	require.Equal(t, 2, result.FileCount)
	require.EqualValues(t, 46, result.TotalSize)
	require.Equal(t, []string{"getChat", "getChatMember", "forwardMessage", "deleteMessage"}, f.calls)
	require.EqualValues(t, 702, f.payloads[len(f.payloads)-2]["message_id"])
	require.EqualValues(t, 9002, f.payloads[len(f.payloads)-1]["message_id"])
	f.calls = nil
	in.ConfirmForward = 0
	repeat, err := f.s.ImportTgMessages(t.Context(), a, in)
	require.NoError(t, err)
	require.Equal(t, result, repeat)
	require.Empty(t, f.calls)
}

func TestImportRestartDuringForward(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, a, in := importFixture(t)
		db, ctx := f.s.db, t.Context()
		normal := f.reply
		f.reply = func(method string, p map[string]any) (int, string) {
			if method == "forwardMessage" {
				// 模拟请求已发出，进程在写回执和释放租约前终止。
				var task model.TgImportTask
				require.NoError(t, db.First(&task).Error)
				require.EqualValues(t, 701, task.PendingSourceID)
				require.Zero(t, task.PendingMessageID)
				require.EqualValues(t, 1, task.ForwardAttempt)
				panic("interrupted forward")
			}
			return normal(method, p)
		}
		require.PanicsWithValue(t, "interrupted forward", func() { _, _ = f.s.ImportTgMessages(ctx, a, in) })
		restarted, err := NewTgBotService(db)
		require.NoError(t, err)
		restarted.client.Transport = f.s.client.Transport
		f.reply, f.calls = normal, nil
		_, err = restarted.ImportTgMessages(ctx, a, in)
		require.ErrorIs(t, err, errImportBusy)
		time.Sleep(importLeaseTime)
		restarted.cleanupImportCopy(ctx)
		_, err = restarted.ImportTgMessages(ctx, a, in)
		require.ErrorContains(t, err, "confirmForward=1")
		require.Empty(t, f.calls)
		in.ConfirmForward = 1
		result, err := restarted.ImportTgMessages(ctx, a, in)
		require.NoError(t, err)
		require.NotZero(t, result.ResourceID)
		require.Equal(t, []string{"getChat", "getChatMember", "forwardMessage", "deleteMessage"}, f.calls)
	})
}

func TestImportForwardRateLimitDoesNotRequireConfirmation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, a, in := importFixture(t)
		normal := f.reply
		f.reply = func(method string, p map[string]any) (int, string) {
			if method == "forwardMessage" {
				return 429, retryIn45
			}
			return normal(method, p)
		}
		_, err := f.s.ImportTgMessages(t.Context(), a, in)
		require.ErrorIs(t, err, telegramRateLimit(45))
		f.reply, f.calls = normal, nil
		time.Sleep(44 * time.Second)
		_, err = f.s.ImportTgMessages(t.Context(), a, in)
		require.ErrorIs(t, err, errImportBusy)
		require.Empty(t, f.calls)
		time.Sleep(time.Second)
		result, err := f.s.ImportTgMessages(t.Context(), a, in)
		require.NoError(t, err)
		require.NotZero(t, result.ResourceID)
		require.Equal(t, []string{"getChat", "getChatMember", "forwardMessage", "deleteMessage"}, f.calls)
	})
}
