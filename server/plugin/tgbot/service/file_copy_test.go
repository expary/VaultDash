package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/stretchr/testify/require"
)

func newPrivateFileCopy(t *testing.T, automatic bool) (*fileFixture, fileUpdate) {
	t.Helper()
	f := newFileFixture(t)
	until := time.Now().UTC().Add(time.Minute)
	f.cfg.AutoCollect, f.cfg.Offset = automatic, 101
	f.cfg.Lease, f.cfg.LeaseUntil = "private-copy", &until
	require.NoError(t, f.s.db.Create(&f.cfg).Error)
	if !automatic {
		f.intake(f.privateMessage(100, 700, "/new 课程"))
	}
	u := f.privateMessage(101, 700, "")
	u.Message.Document = &fileMedia{ID: "private-file", Name: "目录.pdf", Size: 200}
	return f, u
}

func (f *fileFixture) processPrivateFiles(updates ...fileUpdate) error {
	f.t.Helper()
	batch := make([]json.RawMessage, len(updates))
	for i, u := range updates {
		raw, err := json.Marshal(u)
		require.NoError(f.t, err)
		batch[i] = raw
	}
	return f.s.processFileBatch(f.t.Context(), f.bot, &f.cfg, mockToken, batch)
}

func (f *fileFixture) requireNoRows(tables ...any) {
	f.t.Helper()
	for _, table := range tables {
		var n int64
		require.NoError(f.t, f.s.db.Model(table).Count(&n).Error)
		require.Zero(f.t, n, "%T", table)
	}
}

func TestPrivateFileCopyRecoversIndex(t *testing.T) {
	for name, automatic := range map[string]bool{"manual": false, "automatic": true} {
		t.Run(name, func(t *testing.T) {
			f, u := newPrivateFileCopy(t, automatic)
			db := f.s.db
			require.NoError(t, db.Exec("CREATE TRIGGER reject_item BEFORE INSERT ON telegram_resource_items BEGIN SELECT RAISE(ABORT, 'write failure'); END").Error)
			f.reply = func(method string, _ map[string]any) (int, string) {
				if method == "copyMessage" {
					var pending model.TgFileCopy
					require.NoError(t, db.Take(&pending).Error)
					require.Zero(t, pending.MessageID)
					require.Equal(t, f.warehouse.ID, pending.WarehouseID)
					require.Equal(t, f.warehouse.ChatID, pending.ChatID)
					require.Equal(t, "700", pending.SourceChatID)
					require.Equal(t, u.Message.ID, pending.SourceMessageID)
					return 200, `{"ok":true,"result":{"message_id":610}}`
				}
				return 0, ""
			}
			require.ErrorIs(t, f.processPrivateFiles(u), errStorage)
			var receipt model.TgFileCopy
			require.NoError(t, db.Take(&receipt).Error)
			require.EqualValues(t, 610, receipt.MessageID)
			f.requireNoRows(&model.TgResourceItem{})
			if automatic {
				f.requireNoRows(&model.TgResource{}, &model.TgFileDraft{})
			}
			require.NoError(t, db.Exec("DROP TRIGGER reject_item").Error)
			restored, err := NewTgBotService(db)
			require.NoError(t, err)
			restored.client.Transport = f.s.client.Transport
			f.s = restored
			f.cfg, err = restored.GetTgFileConfig(t.Context(), f.bot.OwnerID, f.bot.ID)
			require.NoError(t, err)
			require.EqualValues(t, 101, f.cfg.Offset)
			require.NoError(t, f.processPrivateFiles(u))
			require.EqualValues(t, 102, f.cfg.Offset)
			f.intake(u)
			require.Equal(t, 1, strings.Count(strings.Join(f.calls, "/"), "copyMessage"))
			require.Equal(t, 1, strings.Count(strings.Join(f.calls, "/"), "getChatMember"))
			var items []model.TgResourceItem
			require.NoError(t, db.Find(&items).Error)
			require.Len(t, items, 1)
			require.EqualValues(t, 610, items[0].MessageID)
			require.Equal(t, f.warehouse.ChatID, items[0].ChatID)
			f.requireNoRows(&model.TgFileCopy{})
		})
	}
}

func TestPrivateFileCopyBlocksAlbumDeletionUntilIndexed(t *testing.T) {
	f, first := newPrivateFileCopy(t, true)
	db, ctx := f.s.db, t.Context()
	second := f.privateMessage(102, 700, "")
	first.Message.Album, second.Message.Album = "album-1", "album-1"
	second.Message.Document = &fileMedia{ID: "second-file", Name: "正文.pdf", Size: 300}
	require.NoError(t, f.processPrivateFiles(first))
	var draft model.TgFileDraft
	require.NoError(t, db.Take(&draft).Error)

	// 同一相册第二条已转存，但目录尚未写入。后台删除草稿不能丢掉已确认的回执。
	f.reply = func(method string, _ map[string]any) (int, string) {
		if method == "copyMessage" {
			return 200, `{"ok":true,"result":{"message_id":611}}`
		}
		return 0, ""
	}
	require.NoError(t, db.Exec("CREATE TRIGGER reject_item BEFORE INSERT ON telegram_resource_items BEGIN SELECT RAISE(ABORT, 'write failure'); END").Error)
	require.ErrorIs(t, f.processPrivateFiles(second), errStorage)
	require.EqualValues(t, 102, f.cfg.Offset)
	require.NoError(t, db.Exec("DROP TRIGGER reject_item").Error)
	require.Error(t, f.s.DeleteTgResource(ctx, f.bot.OwnerID, draft.ResourceID))
	var receipt model.TgFileCopy
	require.NoError(t, db.Take(&receipt).Error)
	require.Equal(t, draft.ResourceID, receipt.ResourceID)
	require.Equal(t, second.Message.ID, receipt.SourceMessageID)
	require.EqualValues(t, 611, receipt.MessageID)

	require.NoError(t, f.processPrivateFiles(second))
	require.EqualValues(t, 103, f.cfg.Offset)
	require.Equal(t, 2, strings.Count(strings.Join(f.calls, "/"), "copyMessage"))
	var items []model.TgResourceItem
	require.NoError(t, db.Where("resource_id = ?", draft.ResourceID).Order("position").Find(&items).Error)
	require.Len(t, items, 2)
	require.Equal(t, first.Message.ID, items[0].SourceMessageID)
	require.Equal(t, second.Message.ID, items[1].SourceMessageID)
	require.EqualValues(t, 611, items[1].MessageID)
	f.requireNoRows(&model.TgFileCopy{})
	require.NoError(t, f.s.DeleteTgResource(ctx, f.bot.OwnerID, draft.ResourceID))
	f.requireNoRows(&model.TgFileDraft{}, &model.TgResourceItem{}, &model.TgResource{})
}

func TestPrivateFileCopyLostReceiptAndManualRecovery(t *testing.T) {
	f, u := newPrivateFileCopy(t, false)
	db := f.s.db
	require.NoError(t, db.Exec("CREATE TRIGGER reject_receipt BEFORE UPDATE OF message_id ON telegram_file_copies BEGIN SELECT RAISE(ABORT, 'write failure'); END").Error)
	require.ErrorIs(t, f.processPrivateFiles(u), errStorage)
	require.NoError(t, db.Exec("DROP TRIGGER reject_receipt").Error)
	var pending model.TgFileCopy
	require.NoError(t, db.Take(&pending).Error)
	require.Zero(t, pending.MessageID)
	require.NotZero(t, pending.ResourceID)
	f.requireNoRows(&model.TgResourceItem{})
	// 回执无法保存时重放只提示核对，不阻塞后面的更新。管理员可另发新消息补录。
	before := len(f.calls)
	require.NoError(t, f.processPrivateFiles(u, f.privateMessage(102, 700, "/preview")))
	require.EqualValues(t, 103, f.cfg.Offset)
	require.NotContains(t, f.calls[before:], "copyMessage")
	require.Contains(t, f.payloads[before]["text"], "核对仓库")
	require.Contains(t, f.payloads[before]["text"], "新消息")
	u.UpdateID, u.Message.ID = 103, 103
	require.NoError(t, f.processPrivateFiles(u))
	var items []model.TgResourceItem
	require.NoError(t, db.Find(&items).Error)
	require.Len(t, items, 1)
	require.EqualValues(t, 103, items[0].SourceMessageID)
	f.intake(f.privateMessage(104, 700, "/cancel"))
	f.requireNoRows(&model.TgFileCopy{}, &model.TgResourceItem{}, &model.TgFileDraft{}, &model.TgResource{})
}

func TestPrivateFileCopyRequiresMatchingReceipt(t *testing.T) {
	f, u := newPrivateFileCopy(t, false)
	db := f.s.db
	require.NoError(t, db.Exec("CREATE TRIGGER reject_copy BEFORE INSERT ON telegram_file_copies BEGIN SELECT RAISE(ABORT, 'write failure'); END").Error)
	require.ErrorIs(t, f.processPrivateFiles(u), errStorage)
	require.EqualValues(t, 101, f.cfg.Offset)
	require.NoError(t, db.Exec("DROP TRIGGER reject_copy").Error)
	var draft model.TgFileDraft
	require.NoError(t, db.Take(&draft).Error)
	// 来源相同但仓库不同的回执不能写入当前草稿，也不能触发第二次复制。
	receipt := model.TgFileCopy{
		OwnerID: f.bot.OwnerID, BotRecordID: f.bot.ID, ResourceID: draft.ResourceID,
		SourceChatID: "700", SourceMessageID: u.Message.ID,
		WarehouseID: f.warehouse.ID + 1, ChatID: "-999", MessageID: 610,
	}
	require.NoError(t, db.Create(&receipt).Error)
	require.NoError(t, f.processPrivateFiles(u))
	require.EqualValues(t, 102, f.cfg.Offset)
	require.NotContains(t, f.calls, "copyMessage")
	f.requireNoRows(&model.TgResourceItem{})
}

func TestPrivateFileCopyUnknownOutcome(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
	}{
		{"invalid", 200, "{"},
		{"server error", 503, `{"ok":false,"error_code":503}`},
		{"missing", 200, `{"ok":true,"result":{}}`},
		{"negative", 200, `{"ok":true,"result":{"message_id":-1}}`},
		{"wrong destination", 200, `{"ok":true,"result":{"message_id":610,"chat":{"id":-999}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, u := newPrivateFileCopy(t, true)
			f.reply = func(method string, _ map[string]any) (int, string) {
				if method == "copyMessage" {
					return tc.code, tc.body
				}
				return 0, ""
			}
			require.NoError(t, f.processPrivateFiles(u))
			require.EqualValues(t, 102, f.cfg.Offset)
			f.intake(u)
			require.Equal(t, 1, strings.Count(strings.Join(f.calls, "/"), "copyMessage"))
			require.Contains(t, f.payloads[len(f.calls)-1]["text"], "核对仓库")
			f.requireNoRows(&model.TgResourceItem{}, &model.TgFileDraft{}, &model.TgResource{}, &model.TgShare{})
		})
	}
}

func TestPrivateFileCopyCleanupOnWarehouseRemoval(t *testing.T) {
	f, u := newPrivateFileCopy(t, true)
	f.reply = func(method string, _ map[string]any) (int, string) {
		if method == "copyMessage" {
			return 200, `{"ok":true,"result":{}}`
		}
		return 0, ""
	}
	require.NoError(t, f.processPrivateFiles(u))
	f.requireNoRows(&model.TgFileDraft{}, &model.TgResource{})
	ctx := t.Context()
	require.ErrorIs(t, f.s.DeleteTgWarehouse(ctx, f.bot.OwnerID, f.warehouse.ID), errInUse)
	var receipt model.TgFileCopy
	require.NoError(t, f.s.db.Take(&receipt).Error)
	require.Zero(t, receipt.ResourceID)
	require.Zero(t, receipt.MessageID)
	require.NoError(t, f.s.db.Model(&f.cfg).Update("enabled", false).Error)
	require.NoError(t, f.s.DeleteTgWarehouse(ctx, f.bot.OwnerID, f.warehouse.ID))
	f.requireNoRows(&model.TgFileCopy{})
}

func TestPrivateFileCopyRejectedAndLimited(t *testing.T) {
	f, u := newPrivateFileCopy(t, true)
	f.reply = func(method string, _ map[string]any) (int, string) {
		if method == "copyMessage" {
			return 429, `{"ok":false,"error_code":429,"parameters":{"retry_after":20}}`
		}
		return 0, ""
	}
	require.ErrorIs(t, f.processPrivateFiles(u), telegramRateLimit(20))
	require.EqualValues(t, 101, f.cfg.Offset)
	f.requireNoRows(&model.TgFileCopy{}, &model.TgResource{}, &model.TgFileDraft{})
	f.reply = nil
	require.NoError(t, f.processPrivateFiles(u))
	require.EqualValues(t, 102, f.cfg.Offset)
	f.reply = func(method string, _ map[string]any) (int, string) {
		if method == "copyMessage" {
			return 400, `{"ok":false,"error_code":400}`
		}
		return 0, ""
	}
	u.UpdateID, u.Message.ID = 102, 102
	require.NoError(t, f.processPrivateFiles(u))
	require.EqualValues(t, 103, f.cfg.Offset)
	require.Contains(t, f.payloads[len(f.calls)-1]["text"], "已跳过")
	f.requireNoRows(&model.TgFileCopy{}, &model.TgFileDraft{})
	var items []model.TgResourceItem
	require.NoError(t, f.s.db.Find(&items).Error)
	require.Len(t, items, 1)
	require.EqualValues(t, 101, items[0].SourceMessageID)
}
