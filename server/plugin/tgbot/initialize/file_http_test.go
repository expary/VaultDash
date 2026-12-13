package initialize

import (
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/stretchr/testify/require"
)

// 使用真实路由和独立数据库，仅替换登录身份。所有测试都保持接收器关闭。
func TestFileHTTP(t *testing.T) {
	db, bot, owner, request := botHTTPFixture(t)
	warehouse := model.TgWarehouse{OwnerID: 1, BotRecordID: bot.ID, Enabled: true, Name: "课程", ChatID: "-123"}
	group := model.TgBotGroup{BotRecordID: bot.ID, ChatID: warehouse.ChatID, Title: "测试群", Type: "supergroup", Role: "administrator", Avatar: []byte("test-avatar"), AvatarStatus: "ready", AvatarKey: "private-key"}
	resource := model.TgResource{OwnerID: 1, BotRecordID: bot.ID, WarehouseID: 1, Title: "合集", Status: "ready", FileCount: 1}
	item := model.TgResourceItem{OwnerID: 1, BotRecordID: bot.ID, ResourceID: 1, Kind: "document", FileName: "示例.pdf", FileID: "internal-fid", SourceChatID: "-123", SourceMessageID: 78, MessageID: 12, Position: 1}
	job := model.TgDelivery{OwnerID: 1, BotRecordID: bot.ID, ResourceID: 1, ShareID: 1, UserID: "700", Mode: "all", Status: "success", ItemIDs: []uint{1}, TotalFiles: 1, SentFiles: 1}
	for _, record := range []any{&warehouse, &group, &resource, &item, &job} {
		require.NoError(t, db.Create(record).Error)
	}
	send := func(method, op, body string, code int) map[string]any {
		t.Helper()
		result := request(method, op, body)
		require.EqualValues(t, code, result["code"], op+" "+result["msg"].(string))
		raw, err := json.Marshal(result)
		require.NoError(t, err)
		for _, hidden := range []string{"sealedToken", "ownerId", "internal-fid", "fileId", "fileUniqueId", "messageId", "sourceChatId", "leaseUntil", "nextUpdate", "itemIds", "noticeId"} {
			require.NotContains(t, string(raw), hidden)
		}
		data, _ := result["data"].(map[string]any)
		return data
	}
	botOccupied := func() bool {
		rows := send("GET", "getTgBotList", "", 0)["list"].([]any)
		return rows[0].(map[string]any)["occupied"].(bool)
	}
	require.True(t, botOccupied())
	duplicate := request("POST", "createTgWarehouse", `{"botRecordId":1,"chatId":"-555","name":"重复绑定","enabled":true}`)
	require.EqualValues(t, 7, duplicate["code"])
	require.Contains(t, duplicate["msg"], "占用")
	cfg := `{"botRecordId":1,"adminIds":["700"],"defaultWarehouseId":1,"mode":"all","autoCollect":true,"enabled":false}`
	send("PUT", "updateTgFileConfig", cfg, 0)
	require.Equal(t, []any{"700"}, send("GET", "getTgFileConfig?botRecordId=1", "", 0)["adminIds"])
	for _, status := range []string{"stopped", "running"} {
		require.NoError(t, db.Model(&model.TgFileConfig{}).Where("bot_record_id = ?", bot.ID).UpdateColumn("status", status).Error)
		rows := send("GET", "getTgWarehouseList?botRecordId=1", "", 0)["list"].([]any)
		require.Len(t, rows, 1)
		record := rows[0].(map[string]any)
		require.Equal(t, status, record["receiverStatus"])
		require.Equal(t, true, record["enabled"])
		require.NotContains(t, record, "adminIds")
		require.NotContains(t, record, "lastError")
		chat := record["group"].(map[string]any)
		require.Equal(t, base64.StdEncoding.EncodeToString(group.Avatar), chat["avatar"])
		require.NotContains(t, chat, "avatarKey")
	}
	send("PUT", "updateTgFileConfig", `{"botRecordId":1,"adminIds":[],"mode":"all","enabled":false,"syncCommands":true}`, 0)
	stopped := send("GET", "getTgFileConfig?botRecordId=1", "", 0)
	require.Empty(t, stopped["adminIds"])
	require.Empty(t, stopped["commandStatus"])
	share := `{"resourceId":1,"enabled":true,"mode":"page","maxClaims":3,"protect":true}`
	link := send("POST", "createTgShare", share, 0)
	require.Equal(t, "https://t.me/files_test_bot?start="+link["code"].(string), link["url"])
	detail := send("GET", "getTgResource?id=1", "", 0)
	require.Len(t, detail["items"], 1)
	require.Len(t, detail["shares"], 1)
	version := detail["resource"].(map[string]any)["updatedAt"].(string)
	edit := `{"id":1,"title":"修改后","status":"ready","itemIds":[1],"updatedAt":"` + version + `"}`
	send("PUT", "updateTgResource", edit, 0)
	send("PUT", "updateTgResource", edit, 7)
	for _, list := range []string{"getTgWarehouseList", "getTgResourceList", "getTgShareList", "getTgDeliveryList"} {
		for _, id := range []uint{1, 2} {
			*owner = id
			rows := send("GET", list+"?botRecordId=1&page=1&pageSize=20&startCreatedAt=2020-01-01T00:00:00Z", "", 0)
			require.EqualValues(t, 20, rows["pageSize"])
			require.EqualValues(t, 2-id, rows["total"])
			require.Len(t, rows["list"], int(2-id))
		}
	}
	send("GET", "getTgFileConfig?botRecordId=1", "", 7)
	send("PUT", "updateTgFileConfig", cfg, 7)
	send("PUT", "updateTgResource", edit, 7)
	send("GET", "getTgResource?id=1", "", 7)
	send("POST", "createTgShare", share, 7)
	send("POST", "resetTgShare", `{"id":1}`, 7)
	for _, op := range []string{"deleteTgShare", "deleteTgResource", "deleteTgWarehouse"} {
		send("DELETE", op+"?id=1", "", 7)
	}
	*owner = 1
	send("GET", "getTgResourceList?pageSize=101", "", 7)
	send("GET", "getTgResourceList?startCreatedAt=invalid", "", 7)
	send("POST", "createTgShare", `{"resourceId":1,"mode":"invalid"}`, 7)
	send("DELETE", "deleteTgShare", `{"id":1}`, 7)
	reset := send("POST", "resetTgShare", `{"id":1}`, 0)
	require.NotEqual(t, link["code"], reset["code"])
	for _, op := range []string{"deleteTgShare", "deleteTgResource", "deleteTgWarehouse"} {
		send("DELETE", op+"?id=1", "", 0)
	}
	require.False(t, botOccupied())
}
