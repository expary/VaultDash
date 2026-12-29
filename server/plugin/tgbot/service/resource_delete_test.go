package service

import (
	"fmt"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/stretchr/testify/require"
)

func deletionSet(f *fileFixture, count int) model.TgResource {
	f.t.Helper()
	r := model.TgResource{OwnerID: 10, BotRecordID: f.bot.ID, WarehouseID: f.warehouse.ID, Title: "待删除合集", Status: "ready", FileCount: count}
	require.NoError(f.t, f.s.db.Create(&r).Error)
	for i := 0; i < count; i++ {
		id := int64(r.ID)*10000 + int64(i) + 1
		item := model.TgResourceItem{OwnerID: 10, BotRecordID: f.bot.ID, ResourceID: r.ID, Kind: "photo", Position: i + 1, SourceChatID: f.warehouse.ChatID, SourceMessageID: id, ChatID: f.warehouse.ChatID, MessageID: id, FileID: "test-media"}
		require.NoError(f.t, f.s.db.Create(&item).Error)
	}
	share := model.TgShare{OwnerID: 10, BotRecordID: f.bot.ID, ResourceID: r.ID, Code: randomFileCode(), Enabled: true, Mode: "all"}
	require.NoError(f.t, f.s.db.Create(&share).Error)
	return r
}

func TestResourceDeleteIsLocalAndKeepsHistory(t *testing.T) {
	for _, status := range []string{"ready", "paused", "deleting"} {
		t.Run(status, func(t *testing.T) {
			f := newFileFixture(t)
			r := deletionSet(f, 11)
			require.NoError(t, f.s.db.Model(&r).Updates(map[string]any{"status": status, "warehouse_id": 999}).Error)
			require.NoError(t, f.s.db.Model(&f.bot).Update("sealed_token", []byte("invalid")).Error)
			require.NoError(t, f.s.db.Model(&model.TgResourceItem{}).Where("resource_id = ?", r.ID).
				Updates(map[string]any{"chat_id": "", "message_id": 0, "source_chat_id": "700"}).Error)
			copy := model.TgFileCopy{OwnerID: 10, BotRecordID: f.bot.ID, ResourceID: r.ID,
				WarehouseID: f.warehouse.ID, ChatID: f.warehouse.ChatID, SourceChatID: "700", SourceMessageID: 773}
			history := model.TgDelivery{OwnerID: 10, BotRecordID: f.bot.ID, ResourceID: r.ID, Status: "success", UpdateID: 101, UserID: "700"}
			require.NoError(t, f.s.db.Create(&copy).Error)
			require.NoError(t, f.s.db.Create(&history).Error)
			f.reply = func(string, map[string]any) (int, string) {
				t.Fatal("resource deletion must not call Telegram")
				return 0, ""
			}
			require.NoError(t, f.s.DeleteTgResource(t.Context(), 10, r.ID))
			require.Empty(t, f.calls)
			f.requireNoRows(&model.TgResource{}, &model.TgResourceItem{}, &model.TgShare{}, &model.TgFileCopy{})
			var kept model.TgDelivery
			require.NoError(t, f.s.db.First(&kept, history.ID).Error)
			require.Equal(t, "success", kept.Status)
		})
	}
}

func TestResourceDeleteBatchRollsBack(t *testing.T) {
	for _, reason := range []string{"owner", "missing", "appending", "database"} {
		t.Run(reason, func(t *testing.T) {
			f := newFileFixture(t)
			first, second := deletionSet(f, 1), deletionSet(f, 1)
			id := second.ID
			switch reason {
			case "owner":
				require.NoError(t, f.s.db.Model(&second).Update("owner_id", 11).Error)
			case "missing":
				id = 999
			case "appending":
				draft := model.TgFileDraft{OwnerID: 10, BotRecordID: f.bot.ID, ResourceID: 999, AppendTo: second.ID}
				require.NoError(t, f.s.db.Create(&draft).Error)
			case "database":
				require.NoError(t, f.s.db.Exec(fmt.Sprintf("CREATE TRIGGER reject_resource_delete BEFORE DELETE ON telegram_resources WHEN OLD.id = %d BEGIN SELECT RAISE(ABORT, 'write failure'); END", second.ID)).Error)
			}
			require.Error(t, f.s.DeleteTgResource(t.Context(), 10, first.ID, id))
			for _, table := range []any{&model.TgResource{}, &model.TgResourceItem{}, &model.TgShare{}} {
				var count int64
				require.NoError(t, f.s.db.Model(table).Count(&count).Error)
				require.EqualValues(t, 2, count)
			}
			require.Empty(t, f.calls)
		})
	}
}

func TestResourceDeleteBatchRemovesPendingAndReady(t *testing.T) {
	f := newFileFixture(t)
	pending, ready := deletionSet(f, 1), deletionSet(f, 1)
	require.NoError(t, f.s.db.Model(&pending).Update("status", "deleting").Error)
	require.NoError(t, f.s.DeleteTgResource(t.Context(), 10, pending.ID, ready.ID))
	require.Empty(t, f.calls)
	f.requireNoRows(&model.TgResource{}, &model.TgResourceItem{}, &model.TgShare{})
}
