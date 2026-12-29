package initialize

import (
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/stretchr/testify/require"
)

// 使用真实路由和独立数据库，仅替换登录身份。所有测试都保持接收器关闭。
func TestFileHTTP(t *testing.T) {
	db, bot, owner, request := botHTTPFixture(t)
	rejectResourceDeleteRequests(t)
	warehouse := model.TgWarehouse{OwnerID: 1, BotRecordID: bot.ID, Enabled: true, Name: "课程", ChatID: "-123"}
	group := model.TgBotGroup{BotRecordID: bot.ID, ChatID: warehouse.ChatID, Title: "测试群", Type: "supergroup", Role: "administrator", Avatar: []byte("test-avatar"), AvatarStatus: "ready", AvatarKey: "private-key"}
	resource := model.TgResource{OwnerID: 1, BotRecordID: bot.ID, WarehouseID: 1, Title: "合集", Status: "ready", FileCount: 1}
	item := model.TgResourceItem{OwnerID: 1, BotRecordID: bot.ID, ResourceID: 1, Kind: "document", FileName: "示例.pdf", FileID: "internal-fid", SourceChatID: "-123", SourceMessageID: 78, ChatID: "-123", MessageID: 12, Position: 1}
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

func TestUploadApplicationHTTP(t *testing.T) {
	db, bot, owner, send := botHTTPFixture(t)
	cfg := model.TgFileConfig{OwnerID: 1, BotRecordID: bot.ID, Mode: "all", AdminIDs: []string{"700"}}
	require.NoError(t, db.Create(&cfg).Error)
	for _, id := range []string{"801", "802"} {
		require.NoError(t, db.Create(&model.TgUploadApplication{OwnerID: 1, BotRecordID: bot.ID, UserID: id, Name: "测试"}).Error)
	}
	const path = "getTgUploadApplicationList?botRecordId=1&page=1&pageSize=1"
	const review = "reviewTgUploadApplication"
	const allow = `{"id":1,"botRecordId":1,"decision":"allow"}`
	require.EqualValues(t, 7, send("GET", "getTgUploadApplicationList", "")["code"])
	require.EqualValues(t, 7, send("PUT", review, `{"id":1,"botRecordId":1,"decision":"maybe"}`)["code"])
	*owner = 2
	require.EqualValues(t, 7, send("GET", path, "")["code"])
	require.EqualValues(t, 7, send("PUT", review, allow)["code"])
	*owner = 1
	data := send("GET", path, "")["data"].(map[string]any)
	require.EqualValues(t, 2, data["total"])
	rows := data["list"].([]any)
	require.Len(t, rows, 1)
	row := rows[0].(map[string]any)
	require.NotContains(t, row, "ownerId")
	require.Equal(t, "801", row["userId"])
	require.EqualValues(t, 1, row["ID"])
	reply := send("PUT", review, allow)
	require.EqualValues(t, 0, reply["code"])
	require.Equal(t, []any{"700", "801"}, reply["data"].(map[string]any)["adminIds"])
	require.EqualValues(t, 7, send("PUT", review, allow)["code"])
	reply = send("PUT", review, `{"id":2,"botRecordId":1,"decision":"reject"}`)
	require.EqualValues(t, 0, reply["code"])
	require.Equal(t, []any{"700", "801"}, reply["data"].(map[string]any)["adminIds"])
	require.EqualValues(t, 0, send("GET", path, "")["data"].(map[string]any)["total"])
}

func TestUploadInviteHTTP(t *testing.T) {
	db, bot, owner, send := botHTTPFixture(t)
	const read = "getTgUploadInvite?botRecordId=1"
	const change = "resetTgUploadInvite"
	const remove = "removeTgUploadAdmin?botRecordId=1&userId=812"
	const body = `{"botRecordId":1}`
	require.EqualValues(t, 7, send("GET", "getTgUploadInvite", "")["code"])
	require.EqualValues(t, 7, send("POST", change, "{}")["code"])
	*owner = 2
	require.EqualValues(t, 7, send("GET", read, "")["code"])
	require.EqualValues(t, 7, send("POST", change, body)["code"])
	*owner = 1
	code := send("GET", read, "")["data"].(map[string]any)["code"]
	require.Regexp(t, `^[0-9]{6}$`, code)
	require.Equal(t, code, send("GET", read, "")["data"].(map[string]any)["code"])
	require.EqualValues(t, 0, send("PUT", "updateTgFileConfig", `{"botRecordId":1,"mode":"all","adminIds":["700","812"]}`)["code"])
	require.NoError(t, db.Model(&model.TgFileUploader{}).Where("bot_record_id=? AND user_id=?", bot.ID, "812").UpdateColumns(map[string]any{"avatar": []byte("thumb"), "avatar_key": "private-id"}).Error)
	data := send("GET", "getTgFileConfig?botRecordId=1", "")["data"].(map[string]any)
	profiles := data["adminProfiles"].([]any)
	require.Len(t, profiles, 2)
	raw, err := json.Marshal(data)
	require.NoError(t, err)
	require.Contains(t, string(raw), base64.StdEncoding.EncodeToString([]byte("thumb")))
	for _, hidden := range []string{"private-id", "avatarKey", "inviteCode", "seed", "failures"} {
		require.NotContains(t, string(raw), hidden)
	}
	*owner = 2
	require.EqualValues(t, 7, send("DELETE", remove, "")["code"])
	*owner = 1
	require.EqualValues(t, 7, send("DELETE", "removeTgUploadAdmin?botRecordId=1&userId=-812", "")["code"])
	require.EqualValues(t, 0, send("DELETE", remove, "")["code"])
	updated := send("PUT", "updateTgFileConfig", `{"botRecordId":1,"mode":"page"}`)["data"].(map[string]any)
	require.Equal(t, []any{"700"}, updated["adminIds"])
	require.Equal(t, code, send("GET", read, "")["data"].(map[string]any)["code"])
	fresh := send("POST", change, body)["data"].(map[string]any)["code"]
	require.NotEqual(t, code, fresh)
	require.Equal(t, fresh, send("GET", read, "")["data"].(map[string]any)["code"])
}

func TestLatestDeliveriesBeforeFilteringAndPaging(t *testing.T) {
	db, bot, owner, send := botHTTPFixture(t)
	now := time.Now().UTC().Truncate(time.Second)
	add := func(n int64, account, botID, share uint, user, code, status string, seconds int) {
		t.Helper()
		row := model.TgDelivery{CreatedAt: now.Add(time.Duration(seconds) * time.Second), UpdateID: n, OwnerID: account, BotRecordID: botID, ShareID: share, ResourceID: 1, UserID: user, LinkCode: code, Mode: "catalog", Status: status}
		require.NoError(t, db.Create(&row).Error)
	}
	add(1, 1, bot.ID, 1, "700", "alpha", "success", 0)
	add(2, 1, bot.ID, 1, "700", "alpha", "success", 1)
	add(3, 1, bot.ID, 1, "700", "alpha", "failed", 1)
	add(4, 1, bot.ID, 1, "701", "alpha", "success", 2)
	add(5, 1, bot.ID, 2, "700", "beta", "success", 3)
	add(6, 1, bot.ID, 1, "700", "reset", "success", 4)
	add(7, 1, bot.ID+1, 1, "700", "alpha", "success", 5)
	add(8, 2, bot.ID, 1, "700", "alpha", "success", 6)
	add(9, 1, bot.ID, 1, "700", "alpha", "success", 0)
	check := func(query string, total int, ids ...int) {
		t.Helper()
		result := send("GET", "getTgDeliveryList?"+query, "")
		require.EqualValues(t, 0, result["code"])
		data := result["data"].(map[string]any)
		require.EqualValues(t, total, data["total"])
		list := data["list"].([]any)
		require.Len(t, list, len(ids))
		for i, id := range ids {
			require.EqualValues(t, id, list[i].(map[string]any)["ID"])
		}
	}
	check("pageSize=3", 5, 7, 6, 5)
	check("pageSize=3&page=2", 5, 4, 3)
	check("botRecordId=1&status=success&keyword=alpha", 1, 4)
	check("botRecordId=1&keyword=700&status=failed", 1, 3)
	check("botRecordId=1&endCreatedAt="+now.Format(time.RFC3339), 0)
	*owner = 2
	check("", 1, 8)
	var n int64
	require.NoError(t, db.Model(&model.TgDelivery{}).Count(&n).Error)
	require.EqualValues(t, 9, n)
}

func TestUploadKeyListHidesRevokedAndPreservesCalls(t *testing.T) {
	db, bot, _, send := botHTTPFixture(t)
	for i, name := range []string{"first", "second"} {
		key := model.TgUploadKey{OwnerID: 1, BotRecordID: bot.ID, WarehouseID: 1, Name: name, Digest: name, AllowedIPs: []string{"127.0.0.1"}}
		require.NoError(t, db.Create(&key).Error)
		if i == 1 {
			require.NoError(t, db.Create(&model.TgUploadCall{OwnerID: 1, BotRecordID: bot.ID, KeyID: key.ID, Success: true, Action: "getTgUploadTask"}).Error)
		}
	}
	require.EqualValues(t, 0, send("DELETE", "revokeTgUploadKey?id=2", "")["code"])
	for _, q := range []string{"", "&status=enabled"} {
		data := send("GET", "getTgUploadKeyList?pageSize=1"+q, "")["data"].(map[string]any)
		require.EqualValues(t, 1, data["total"])
		require.Equal(t, "first", data["list"].([]any)[0].(map[string]any)["name"])
	}
	require.EqualValues(t, 0, send("GET", "getTgUploadKeyList?keyword=second", "")["data"].(map[string]any)["total"])
	require.EqualValues(t, 1, send("GET", "getTgUploadKeyList?keyword=second&status=revoked", "")["data"].(map[string]any)["total"])
	require.EqualValues(t, 1, send("GET", "getTgUploadCallList?keyId=2", "")["data"].(map[string]any)["total"])
}

func TestFileListKindsAndRecipients(t *testing.T) {
	db, bot, _, send := botHTTPFixture(t)
	for _, entry := range []any{
		&model.TgWarehouse{OwnerID: 1, BotRecordID: bot.ID, ChatID: "-905", Enabled: true},
		&model.TgResource{OwnerID: 1, BotRecordID: bot.ID, WarehouseID: 1, Title: "课程", Status: "ready"},
		&model.TgShare{OwnerID: 1, BotRecordID: bot.ID, ResourceID: 1, Code: "old"},
		&model.TgShare{OwnerID: 1, BotRecordID: bot.ID, ResourceID: 1, Code: "current", Claims: 4},
	} {
		require.NoError(t, db.Create(entry).Error)
	}
	for n, item := range []model.TgResourceItem{
		{Kind: "document", FileName: "course.MP4"}, {Kind: "video"}, {Kind: "document", MimeType: "image/png"}, {Kind: "document", FileName: "guide.pdf"}, {Kind: "audio", OwnerID: 2}, {Kind: "text", BotRecordID: bot.ID + 1},
	} {
		if item.OwnerID == 0 {
			item.OwnerID = 1
		}
		if item.BotRecordID == 0 {
			item.BotRecordID = bot.ID
		}
		item.ResourceID = 1
		item.SourceMessageID = int64(n + 1)
		require.NoError(t, db.Create(&item).Error)
	}
	for n, d := range []model.TgDelivery{
		{UserID: "1"}, {UserID: "1"}, {UserID: "2"}, {UserID: "1", Status: "failed"}, {UserID: "3", Status: "partial"}, {UserID: "4", Status: "failed"},
		{UserID: "5", LinkCode: "previous"}, {UserID: "6", OwnerID: 2}, {UserID: "7", ShareID: 1}, {UserID: "8", BotRecordID: bot.ID + 1}, {UserID: "9", ResourceID: 2}, {UserID: ""},
	} {
		if d.OwnerID == 0 {
			d.OwnerID = 1
		}
		if d.BotRecordID == 0 {
			d.BotRecordID = bot.ID
		}
		if d.ShareID == 0 {
			d.ShareID = 2
		}
		if d.Status == "" {
			d.Status = "success"
		}
		if d.LinkCode == "" {
			d.LinkCode = "current"
		}
		if d.ResourceID == 0 {
			d.ResourceID = 1
		}
		d.UpdateID = int64(n + 1)
		require.NoError(t, db.Create(&d).Error)
	}
	list := func(op string) []any {
		t.Helper()
		result := send("GET", op, "")
		require.EqualValues(t, 0, result["code"], result["msg"])
		return result["data"].(map[string]any)["list"].([]any)
	}
	shares := list("getTgShareList?page=1&pageSize=1")
	require.Len(t, shares, 1)
	row := shares[0].(map[string]any)
	require.EqualValues(t, 2, row["recipientCount"])
	require.EqualValues(t, 4, row["claims"])
	require.Equal(t, "https://t.me/files_test_bot?start=current", row["url"])
	require.EqualValues(t, 0, list("getTgShareList?page=2&pageSize=1")[0].(map[string]any)["recipientCount"])
	kinds := []any{"document", "photo", "video"}
	require.Equal(t, kinds, row["kinds"])
	require.Equal(t, kinds, list("getTgResourceList?kind=photo")[0].(map[string]any)["kinds"])
	require.Empty(t, list("getTgResourceList?kind=audio"))
	require.Empty(t, list("getTgResourceList?kind=text"))
	require.NoError(t, db.Model(&model.TgShare{}).Where("id = ?", 2).Update("code", "replacement").Error)
	require.EqualValues(t, 0, list("getTgShareList")[0].(map[string]any)["recipientCount"])
}
