package initialize

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/stretchr/testify/require"
)

func TestFileBatchDeleteHTTP(t *testing.T) {
	for _, kind := range []string{"Resource", "Share", "Delivery"} {
		t.Run(kind, func(t *testing.T) {
			db, bot, _, send := botHTTPFixture(t)
			for i := uint(1); i <= 3; i++ {
				owner := uint(1)
				if i == 3 {
					owner = 2
				}
				var row any
				switch kind {
				case "Resource":
					row = &model.TgResource{ID: i, OwnerID: owner, BotRecordID: bot.ID, Status: "ready"}
				case "Share":
					row = &model.TgShare{ID: i, OwnerID: owner, BotRecordID: bot.ID, Code: string(rune('a' + i)), Enabled: true}
				case "Delivery":
					row = &model.TgDelivery{ID: i, OwnerID: owner, BotRecordID: bot.ID, Status: "success", UpdateID: int64(i), UserID: string(rune('a' + i))}
				}
				require.NoError(t, db.Create(row).Error)
			}
			path := "deleteTg" + kind
			table := map[string]string{"Resource": "telegram_resources", "Share": "telegram_shares", "Delivery": "telegram_deliveries"}[kind]
			visibleCount := func() int64 {
				q := db.Table(table)
				if kind == "Delivery" {
					q = q.Where("hidden_at IS NULL")
				}
				var count int64
				require.NoError(t, q.Count(&count).Error)
				return count
			}
			for _, query := range []string{
				"", "?ids=1&ids=1", "?ids=0", "?ids=-1", "?id=1&ids=2", "?ids=1&ids=3", "?ids=1&ids=999", "?" + strings.Repeat("ids=1&", 101),
			} {
				require.EqualValues(t, 7, send("DELETE", path+query, "")["code"], query)
				require.EqualValues(t, 3, visibleCount(), "a rejected batch must roll back all changes")
			}
			require.EqualValues(t, 0, send("DELETE", path+"?ids=1&ids=2", "")["code"])
			require.EqualValues(t, 1, visibleCount())
			require.EqualValues(t, 7, send("DELETE", path+"?id=3", "")["code"])
		})
	}
}

func TestDeleteDeliveryKeepsHistoryAndStatistics(t *testing.T) {
	db, bot, _, send := botHTTPFixture(t)
	resource := model.TgResource{OwnerID: 1, BotRecordID: bot.ID, Title: "合集", Status: "ready"}
	require.NoError(t, db.Create(&resource).Error)
	share := model.TgShare{OwnerID: 1, BotRecordID: bot.ID, ResourceID: resource.ID, Code: "R_history", Enabled: true, Claims: 2, MaxClaims: 5}
	require.NoError(t, db.Create(&share).Error)
	old := model.TgDelivery{OwnerID: 1, BotRecordID: bot.ID, ResourceID: resource.ID, ShareID: share.ID, LinkCode: share.Code, UserID: "700", Status: "success", UpdateID: 10, CreatedAt: time.Now().Add(-time.Hour)}
	latest := old
	latest.CreatedAt, latest.UpdateID, latest.Status = time.Now(), 11, "failed"
	require.NoError(t, db.Create(&old).Error)
	require.NoError(t, db.Create(&latest).Error)
	list := func() map[string]any { return send("GET", "getTgDeliveryList", "")["data"].(map[string]any) }
	require.EqualValues(t, 1, list()["total"])
	require.EqualValues(t, 0, send("DELETE", "deleteTgDelivery?id=2", "")["code"])
	require.EqualValues(t, 0, list()["total"], "the older attempt must stay hidden")
	var total int64
	require.NoError(t, db.Model(&model.TgDelivery{}).Count(&total).Error)
	require.EqualValues(t, 2, total, "delivery receipts must remain for deduplication")
	shares := send("GET", "getTgShareList", "")["data"].(map[string]any)["list"].([]any)
	require.EqualValues(t, 1, shares[0].(map[string]any)["recipientCount"])
	require.NoError(t, db.First(&share, share.ID).Error)
	require.Equal(t, 2, share.Claims)
	next := old
	next.ID, next.CreatedAt, next.UpdateID = 0, time.Now().Add(time.Second), 12
	require.NoError(t, db.Create(&next).Error)
	require.EqualValues(t, 1, list()["total"], "a new claim should be visible")
}

func TestResourceBatchRollbackPreservesRelatedRows(t *testing.T) {
	db, bot, _, send := botHTTPFixture(t)
	rejectResourceDeleteRequests(t)
	w := model.TgWarehouse{ID: 1, OwnerID: 1, BotRecordID: bot.ID, ChatID: "-123", Enabled: true}
	require.NoError(t, db.Create(&w).Error)
	rows := []model.TgResource{
		{ID: 1, OwnerID: 1, BotRecordID: bot.ID, WarehouseID: 1, Status: "ready"},
		{ID: 2, OwnerID: 1, BotRecordID: bot.ID, WarehouseID: 1, Status: "ready"},
	}
	item := model.TgResourceItem{OwnerID: 1, BotRecordID: bot.ID, ResourceID: 1, SourceChatID: "-123", SourceMessageID: 42}
	share := model.TgShare{OwnerID: 1, BotRecordID: bot.ID, ResourceID: 1, Code: "R_related"}
	draft := model.TgFileDraft{OwnerID: 1, BotRecordID: bot.ID, ResourceID: 3, AppendTo: 2}
	for _, row := range []any{&rows, &item, &share, &draft} {
		require.NoError(t, db.Create(row).Error)
	}
	require.EqualValues(t, 7, send("DELETE", "deleteTgResource?ids=1&ids=2", "")["code"])
	for _, row := range []any{&model.TgResource{}, &model.TgResourceItem{}, &model.TgShare{}} {
		var count int64
		require.NoError(t, db.Model(row).Where("id = 1").Count(&count).Error)
		require.EqualValues(t, 1, count)
	}
	require.NoError(t, db.Delete(&draft).Error)
	require.EqualValues(t, 0, send("DELETE", "deleteTgResource?ids=1&ids=2", "")["code"])
	for _, row := range []any{&model.TgResource{}, &model.TgResourceItem{}, &model.TgShare{}} {
		var count int64
		require.NoError(t, db.Model(row).Count(&count).Error)
		require.Zero(t, count)
	}
}

func TestDeleteDeliveryRejectsActiveBatches(t *testing.T) {
	for _, state := range []string{"queued", "sending", "waiting", "reserved", "pending"} {
		t.Run(state, func(t *testing.T) {
			db, bot, _, send := botHTTPFixture(t)
			done := model.TgDelivery{OwnerID: 1, BotRecordID: bot.ID, Status: "success", UpdateID: 1}
			active := model.TgDelivery{OwnerID: 1, BotRecordID: bot.ID, Status: "partial", UpdateID: 2}
			switch state {
			case "queued", "sending":
				active.Status = state
			case "waiting":
				active.Waiting = true
			case "reserved":
				active.Reserved = true
			case "pending":
				active.PendingReceipt = true
			}
			require.NoError(t, db.Create(&done).Error)
			require.NoError(t, db.Create(&active).Error)
			require.EqualValues(t, 7, send("DELETE", "deleteTgDelivery?ids=1&ids=2", "")["code"])
			require.NoError(t, db.First(&done, done.ID).Error)
			require.Nil(t, done.HiddenAt, "the entire batch must roll back")
		})
	}
}

// 删除后台资源不应向 Telegram 发起请求。
type resourceDeleteTransport func(*http.Request) (*http.Response, error)

func (f resourceDeleteTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func rejectResourceDeleteRequests(t *testing.T) {
	t.Helper()
	previous := http.DefaultTransport
	http.DefaultTransport = resourceDeleteTransport(func(*http.Request) (*http.Response, error) {
		t.Error("resource deletion must not call Telegram")
		return nil, errors.New("unexpected Telegram request")
	})
	t.Cleanup(func() { http.DefaultTransport = previous })
}
