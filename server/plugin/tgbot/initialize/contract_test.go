package initialize

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/docs"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	tgRes "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/router"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 路由、权限目录和 Swagger 必须使用相同的路径及请求方法。
func TestTgBotApiContract(t *testing.T) {
	db := installTestDB(t)
	require.NoError(t, Install(db))
	var apis []system.SysApi
	require.NoError(t, db.Where("api_group = ?", "Telegram Bot").Find(&apis).Error)
	var spec struct {
		Paths       map[string]map[string]struct{ Security []map[string][]string }
		Definitions map[string]struct{ Properties map[string]any }
	}
	require.NoError(t, json.Unmarshal([]byte(docs.SwaggerInfo.ReadDoc()), &spec))
	engine := gin.New()
	router.RouterGroupApp.InitTgBotRouter(engine.Group("/tgBot"))
	var paths, registered, documented []string
	for _, api := range apis {
		paths = append(paths, api.Method+" "+api.Path)
	}
	for _, route := range engine.Routes() {
		registered = append(registered, route.Method+" "+route.Path)
	}
	for path, methods := range spec.Paths {
		if !strings.HasPrefix(path, "/tgBot/") {
			continue
		}
		for method, operation := range methods {
			documented = append(documented, strings.ToUpper(method)+" "+path)
			require.Contains(t, operation.Security, map[string][]string{"ApiKeyAuth": {}})
		}
	}
	require.Len(t, paths, 65)
	require.NotContains(t, registered, "PUT /tgBot/switchTgBotEndpoint")
	require.NotContains(t, spec.Definitions, "request.TgBotEndpointReq")
	require.ElementsMatch(t, paths, registered)
	require.ElementsMatch(t, paths, documented)
	// 包括 GVA_MODEL 的时间字段，防止生成文档时改变字段大小写。
	for name, value := range map[string]any{
		"response.TgDashboard": tgRes.TgDashboard{}, "response.TgDashboardChannel": tgRes.TgDashboardChannel{}, "response.TgDashboardDay": tgRes.TgDashboardDay{},
		"response.TgDashboardPost": tgRes.TgDashboardPost{}, "response.TgDashboardSyncResult": tgRes.TgDashboardSyncResult{}, "response.TgDashboardBot": tgRes.TgDashboardBot{},
		"model.TgChatProfile":     model.TgChatProfile{},
		"model.TgPublishCategory": model.TgPublishCategory{}, "model.TgPublishTemplate": model.TgPublishTemplate{}, "model.TgPublishTarget": model.TgPublishTarget{}, "model.TgPublishTask": model.TgPublishTask{},
		"response.TgPublishResource": tgRes.TgPublishResource{}, "response.TgPublishRuleInfo": tgRes.TgPublishRuleInfo{}, "response.TgPublishPreview": tgRes.TgPublishPreview{}, "response.TgPublishRoute": tgRes.TgPublishRoute{},
		"model.TgBot": model.TgBot{}, "model.TgBotGroup": model.TgBotGroup{}, "model.TgBotHealth": model.TgBotHealth{},
		"model.TgFileConfig": model.TgFileConfig{}, "model.TgResourceItem": model.TgResourceItem{},
		"model.TgUploadProfile": model.TgUploadProfile{}, "response.TgUploadInviteCode": tgRes.TgUploadInviteCode{},
		"model.TgUploadApplication": model.TgUploadApplication{}, "response.TgUploadReview": tgRes.TgUploadReview{},
		"response.TgWarehouseInfo": tgRes.TgWarehouseInfo{}, "response.TgResourceInfo": tgRes.TgResourceInfo{},
		"response.TgResourceDetail": tgRes.TgResourceDetail{}, "response.TgShareInfo": tgRes.TgShareInfo{},
		"response.TgShareListItem": tgRes.TgShareListItem{},
		"response.TgDeliveryInfo":  tgRes.TgDeliveryInfo{},
		"response.TgUploadInfo":    tgRes.TgUploadInfo{}, "response.TgUploadKeyInfo": tgRes.TgUploadKeyInfo{}, "model.TgUploadFile": model.TgUploadFile{}, "model.TgUploadCall": model.TgUploadCall{}, "response.TgBotEndpoint": tgRes.TgBotEndpoint{},
	} {
		data, err := json.Marshal(value)
		require.NoError(t, err)
		var fields map[string]any
		require.NoError(t, json.Unmarshal(data, &fields))
		require.Len(t, spec.Definitions[name].Properties, len(fields))
		for key := range fields {
			require.Contains(t, spec.Definitions[name].Properties, key)
		}
	}
}

func botHTTPFixture(t *testing.T) (*gorm.DB, model.TgBot, *uint, func(string, string, string) map[string]any) {
	t.Helper()
	db := installTestDB(t)
	require.NoError(t, Gorm(db))
	t.Setenv("VAULTDASH_BOT_KEY_FILE", filepath.Join(t.TempDir(), "test.key"))
	store, err := service.NewTgBotService(db)
	require.NoError(t, err)
	previous := service.ServiceGroupApp.TgBotService
	service.ServiceGroupApp.TgBotService = *store
	t.Cleanup(func() { service.ServiceGroupApp.TgBotService = previous })
	bot := model.TgBot{OwnerID: 1, BotID: "101", Name: "测试", TgBotHealth: model.TgBotHealth{Username: "files_test_bot"}, SealedToken: []byte("test")}
	require.NoError(t, db.Create(&bot).Error)
	owner := uint(1)
	engine := gin.New()
	group := engine.Group("/tgBot", func(c *gin.Context) {
		c.Set("claims", &systemReq.CustomClaims{BaseClaims: systemReq.BaseClaims{ID: owner}})
	})
	router.RouterGroupApp.InitTgBotRouter(group)
	send := func(method, path, body string) map[string]any {
		t.Helper()
		r := httptest.NewRequest(method, "/tgBot/"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		require.Equal(t, http.StatusOK, w.Code)
		var result map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
		require.Len(t, result, 3)
		require.Contains(t, result, "msg")
		require.Contains(t, result, "data")
		require.Contains(t, result, "code")
		return result
	}
	return db, bot, &owner, send
}

func TestDashboardHTTP(t *testing.T) {
	_, bot, owner, send := botHTTPFixture(t)
	res := send("GET", "getTgDashboard", "")
	require.EqualValues(t, 0, res["code"])
	data := res["data"].(map[string]any)
	require.Len(t, data["trend"], 30)
	item := data["bots"].([]any)[0].(map[string]any)
	require.NotContains(t, item, "ownerId")
	require.NotContains(t, item, "sealedToken")
	require.EqualValues(t, bot.ID, item["ID"])
	require.EqualValues(t, 7, send("GET", "getTgDashboard?botRecordId=-1", "")["code"])
	require.EqualValues(t, 7, send("POST", "syncTgDashboardChannel", "{}")["code"])
	*owner = 2
	require.EqualValues(t, 7, send("GET", "getTgDashboard?botRecordId="+strconv.Itoa(int(bot.ID)), "")["code"])
	require.EqualValues(t, 7, send("POST", "syncTgDashboardChannel", `{"botRecordId":1,"chatId":"-1001234567890"}`)["code"])
}

func TestTgBotListAndDelete(t *testing.T) {
	db, bot, _, send := botHTTPFixture(t)
	for _, q := range []string{"page=0", "pageSize=101", "page=1000001", "keyword=" + strings.Repeat("字", 65)} {
		require.EqualValues(t, 7, send("GET", "getTgBotList?"+q, "")["code"])
	}
	res := send("GET", "getTgBotList", "")
	require.EqualValues(t, 0, res["code"])
	data := res["data"].(map[string]any)
	require.Len(t, data, 4)
	require.EqualValues(t, 1, data["page"])
	require.EqualValues(t, 10, data["pageSize"])
	require.EqualValues(t, 1, data["total"])
	item := data["list"].([]any)[0].(map[string]any)
	require.EqualValues(t, bot.ID, item["ID"])
	require.NotContains(t, item, "sealedToken")
	require.NotContains(t, item, "ownerId")
	require.NotContains(t, item, "apiMode")
	require.EqualValues(t, 7, send("DELETE", "deleteTgBot", `{"id":1}`)["code"])
	require.EqualValues(t, 0, send("DELETE", "deleteTgBot?id="+strconv.Itoa(int(bot.ID)), "")["code"])
	var count int64
	require.NoError(t, db.Unscoped().Model(&model.TgBot{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestSharedEndpointHTTP(t *testing.T) {
	t.Setenv("VAULTDASH_TG_FILES_DIR", "")
	_, _, _, send := botHTTPFixture(t)
	result := send(http.MethodGet, "getTgBotEndpoint", "")
	require.EqualValues(t, 0, result["code"])
	require.Equal(t, map[string]any{"localReady": false, "localAddress": "http://127.0.0.1:8081", "maxFileSize": float64(2000 << 20)}, result["data"])
}

func TestPublishHTTPPreviewAndQueueIsolation(t *testing.T) {
	db, bot, owner, send := botHTTPFixture(t)
	encode := func(value any) string { b, err := json.Marshal(value); require.NoError(t, err); return string(b) }
	put := func(path string, fields map[string]any) {
		fields["botRecordId"] = bot.ID
		result := send(http.MethodPut, path, encode(fields))
		require.EqualValues(t, 0, result["code"], result)
	}
	put("saveTgPublishCategory", map[string]any{"name": "旅行"})
	put("saveTgPublishTemplate", map[string]any{"name": "预览", "body": "{标题}", "mode": "video", "photoCount": 1, "intervalSeconds": 2})
	target := model.TgPublishTarget{OwnerID: *owner, BotRecordID: bot.ID, Title: "旅行群", Type: "group", ChatID: "-201", Enabled: true}
	require.NoError(t, db.Create(&target).Error)
	var cat model.TgPublishCategory
	var tpl model.TgPublishTemplate
	require.NoError(t, db.First(&cat).Error)
	require.NoError(t, db.First(&tpl).Error)
	put("saveTgPublishRule", map[string]any{"targetId": target.ID, "templateId": tpl.ID, "categoryIds": []uint{cat.ID}, "enabled": true})
	var rule model.TgPublishRule
	require.NoError(t, db.First(&rule).Error)
	put("saveTgPublishRule", map[string]any{"id": rule.ID, "targetId": target.ID, "templateId": tpl.ID, "allCategories": true, "enabled": true})
	rules := send("GET", "getTgPublishRuleList?page=1&pageSize=10", "")
	require.EqualValues(t, 0, rules["code"], rules)
	listed := rules["data"].(map[string]any)["list"].([]any)[0].(map[string]any)
	require.Equal(t, true, listed["allCategories"])
	require.Empty(t, listed["categoryIds"])
	w := model.TgWarehouse{OwnerID: *owner, BotRecordID: bot.ID, Name: "私有仓库", ChatID: "-123", Enabled: true}
	require.NoError(t, db.Create(&w).Error)
	r := model.TgResource{OwnerID: *owner, BotRecordID: bot.ID, WarehouseID: w.ID, Title: "北欧 #旅行", Status: "ready", FileCount: 2}
	require.NoError(t, db.Create(&r).Error)
	for i, k := range []string{"photo", "video"} {
		require.NoError(t, db.Create(&model.TgResourceItem{OwnerID: *owner, BotRecordID: bot.ID, ResourceID: r.ID, Kind: k, Position: i + 1, SourceChatID: w.ChatID, SourceMessageID: int64(i + 1), FileID: "private-reference"}).Error)
	}
	payload := map[string]any{"resourceId": r.ID}
	result := send("POST", "previewTgPublish", encode(payload))
	require.EqualValues(t, 0, result["code"], result)
	v := result["data"].(map[string]any)
	require.Len(t, v["routes"], 1)
	route := v["routes"].([]any)[0].(map[string]any)
	require.Equal(t, []any{route["videoIds"]}, route["replyBatches"])
	require.NotContains(t, encode(v), "private-reference")
	payload["version"] = v["version"]
	payload["content"] = v["content"]
	payload["targetIds"] = []uint{target.ID}
	payload["scheduledAt"] = "2099-01-01T12:00:00+08:00"
	request := encode(payload)
	*owner = 2
	require.EqualValues(t, 7, send("POST", "submitTgPublish", request)["code"])
	*owner = 1
	result = send("POST", "submitTgPublish", request)
	require.EqualValues(t, 0, result["code"], result)
	require.EqualValues(t, 7, send("POST", "submitTgPublish", request)["code"])
	result = send("GET", "getTgPublishTaskList?kind=queue&page=1&pageSize=10", "")
	require.EqualValues(t, 0, result["code"])
	page := result["data"].(map[string]any)
	require.EqualValues(t, 1, page["total"])
	require.NotContains(t, encode(page), "private-reference")
	require.NotContains(t, encode(page), "dedupeKey")
	task := page["list"].([]any)[0].(map[string]any)
	require.Equal(t, route["replyBatches"], task["replyBatches"])
	require.Equal(t, "2099-01-01T04:00:00Z", task["scheduledAt"])
	require.EqualValues(t, 1, task["version"])
	cancel := map[string]any{"id": task["ID"], "action": "cancel", "version": task["version"]}
	*owner = 2
	page = send("GET", "getTgPublishTaskList", "")["data"].(map[string]any)
	require.Zero(t, page["total"])
	require.EqualValues(t, 7, send("PUT", "updateTgPublishTask", encode(cancel))["code"])
	*owner = 1
	require.EqualValues(t, 7, send("PUT", "updateTgPublishTask", encode(map[string]any{"id": task["ID"], "action": "cancel"}))["code"])
	put("updateTgPublishTask", cancel)
	require.EqualValues(t, 7, send("PUT", "updateTgPublishTask", encode(cancel))["code"])
	require.EqualValues(t, 7, send("GET", "getTgPublishTaskList?pageSize=101", "")["code"])
}
