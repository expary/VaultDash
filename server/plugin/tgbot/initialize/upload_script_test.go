package initialize

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/router"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// 真实内网上传路由和脚本。故意中断一个仓库的第二片，验证另一个仓库可以排队、重跑只补缺片。
func TestUploadQueueScript(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil || exec.CommandContext(t.Context(), python, "-c", "import sys; sys.exit(sys.version_info < (3, 11))").Run() != nil {
		t.Skip("上传示例需要 Python 3.11 或更高版本")
	}
	db, a, _, _ := botHTTPFixture(t)
	conn, err := db.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	b := model.TgBot{OwnerID: a.OwnerID, BotID: "202", Name: "B", SealedToken: []byte("test")}
	require.NoError(t, db.Create(&b).Error)
	dir := t.TempDir()
	jobs := []map[string]any{}
	for i, bot := range []model.TgBot{a, b} {
		w := model.TgWarehouse{OwnerID: a.OwnerID, BotRecordID: bot.ID, Enabled: true, ChatID: fmt.Sprint(-100 - i), Name: bot.Name}
		require.NoError(t, db.Create(&w).Error)
		secret := "vd_" + strings.Repeat(fmt.Sprint(i), 64)
		digest := sha256.Sum256([]byte(secret))
		key := model.TgUploadKey{OwnerID: a.OwnerID, BotRecordID: bot.ID, WarehouseID: w.ID, Name: w.Name, Digest: hex.EncodeToString(digest[:]), AllowedIPs: []string{"127.0.0.1"}}
		require.NoError(t, db.Create(&key).Error)
		t.Setenv(fmt.Sprintf("VAULTDASH_UPLOAD_KEY_%d", w.ID), secret)
		file := filepath.Join(dir, fmt.Sprintf("doc-%d.txt", i))
		size := 18
		if i == 0 {
			size = (16 << 20) + 9
		}
		require.NoError(t, os.WriteFile(file, bytes.Repeat([]byte{byte('a' + i)}, size), 0600))
		jobs = append(jobs, map[string]any{"warehouseId": w.ID, "requestId": fmt.Sprintf("resource-%d", i), "paths": []string{file}, "autoShare": false})
	}
	body, err := json.Marshal(jobs)
	require.NoError(t, err)
	manifest := filepath.Join(dir, "jobs.json")
	require.NoError(t, os.WriteFile(manifest, body, 0600))
	engine := gin.New()
	router.RouterGroupApp.InitInternalUploads(engine.Group("/tgBot"))
	var interrupted atomic.Bool
	var chunkCount atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/uploadTgFileChunk") {
			chunkCount.Add(1)
			if r.URL.Query().Get("offset") == "16777216" && interrupted.CompareAndSwap(false, true) {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
		}
		engine.ServeHTTP(w, r)
	}))
	defer mock.Close()
	_, port, err := net.SplitHostPort(mock.Listener.Addr().String())
	require.NoError(t, err)
	for i := 0; i < 3; i++ {
		args := []string{"../../../../deploy/telegram/upload_queue.py", manifest, "--port", port}
		if i == 2 {
			args = append(args, "--base-url", mock.URL+"/tgBot/")
		}
		cmd := exec.CommandContext(t.Context(), python, args...)
		out, e := cmd.CombinedOutput()
		if i == 0 {
			require.Error(t, e)
			require.True(t, interrupted.Load())
			require.Contains(t, string(out), "resource-1")
			require.Contains(t, string(out), "HTTP 503")
		} else {
			require.NoError(t, e, string(out))
		}
	}
	var results []model.TgUploadTask
	require.NoError(t, db.Order("warehouse_id").Find(&results).Error)
	require.Len(t, results, 2)
	require.Equal(t, a.ID, results[0].BotRecordID)
	require.Equal(t, b.ID, results[1].BotRecordID)
	for _, task := range results {
		require.Equal(t, "queued", task.Status)
		require.Equal(t, task.Received, task.TotalSize)
		require.False(t, task.AutoShare)
	}
	require.EqualValues(t, 4, chunkCount.Load())

	check := func(args ...string) (string, error) {
		args = append([]string{"../../../../deploy/telegram/upload_queue.py", "--base-url", mock.URL + "/tgBot/"}, args...)
		out, err := exec.CommandContext(t.Context(), python, args...).CombinedOutput()
		require.NotContains(t, string(out), "vd_")
		return string(out), err
	}
	first := results[0]
	status := []string{"--status", fmt.Sprint(first.WarehouseID), fmt.Sprint(first.ID)}
	out, err := check(status...)
	require.NoError(t, err, out)
	require.Contains(t, out, "queued")
	out, err = check(append(status, "--wait", "--timeout", "1")...)
	require.Error(t, err)
	require.Contains(t, out, "等待超时")
	resource := model.TgResource{ID: 42, OwnerID: a.OwnerID, BotRecordID: a.ID, WarehouseID: first.WarehouseID, Title: first.Title, Status: "ready"}
	require.NoError(t, db.Create(&resource).Error)
	share := model.TgShare{OwnerID: a.OwnerID, BotRecordID: a.ID, ResourceID: resource.ID, Code: "R_demo", Enabled: true}
	require.NoError(t, db.Create(&share).Error)
	require.NoError(t, db.Model(&first).Updates(map[string]any{
		"status": "success", "resource_id": share.ResourceID, "share_id": share.ID, "sent_files": 1,
	}).Error)
	out, err = check(status...)
	require.NoError(t, err, out)
	require.Contains(t, out, "资源 #42")
	require.NotContains(t, out, "R_demo")
	out, err = check(append(status, "--wait", "--show-link")...)
	require.NoError(t, err, out)
	require.Contains(t, out, "https://t.me/files_test_bot?start=R_demo")
	require.NoError(t, db.Model(&first).Update("status", "uncertain").Error)
	out, err = check(status...)
	require.Error(t, err)
	require.Contains(t, out, "uncertain")
	require.EqualValues(t, 4, chunkCount.Load())
}

func TestUploadSourceIPAndTrustedProxy(t *testing.T) {
	db, bot, _, _ := botHTTPFixture(t)
	w := model.TgWarehouse{OwnerID: bot.OwnerID, BotRecordID: bot.ID, ChatID: "-123", Enabled: true}
	require.NoError(t, db.Create(&w).Error)
	secret := "vd_" + strings.Repeat("a", 64)
	digest := sha256.Sum256([]byte(secret))
	key := model.TgUploadKey{OwnerID: bot.OwnerID, BotRecordID: bot.ID, WarehouseID: w.ID,
		Name: "public", Digest: hex.EncodeToString(digest[:]), AllowedIPs: []string{"203.0.113.0/24", "2001:db8:1::/48"}}
	require.NoError(t, db.Create(&key).Error)
	task := model.TgUploadTask{OwnerID: bot.OwnerID, BotRecordID: bot.ID, WarehouseID: w.ID, KeyID: key.ID, RequestID: "auth", Status: "receiving"}
	require.NoError(t, db.Create(&task).Error)
	engine := gin.New()
	router.RouterGroupApp.InitInternalUploads(engine.Group("/tgBot"))
	for _, tc := range []struct {
		name, peer, forwarded, trust string
		allow                        bool
	}{
		{"direct-public", "203.0.113.8:80", "", "", true},
		{"direct-ipv6", "[2001:db8:1::8]:80", "", "", true},
		{"mapped", "[::ffff:203.0.113.8]:80", "", "", true},
		{"outside-range", "198.51.100.8:80", "", "", false},
		{"untrusted-header", "198.51.100.8:80", "203.0.113.8", "1", false},
		{"proxy-off", "127.0.0.1:80", "203.0.113.8", "", false},
		{"trusted-proxy", "127.0.0.1:80", "203.0.113.8", "1", true},
		{"trusted-ipv6-proxy", "[::1]:80", "2001:db8:1::8", "1", true},
		{"proxy-outside-range", "127.0.0.1:80", "198.51.100.8", "1", false},
		{"proxy-invalid", "127.0.0.1:80", "unknown", "1", false},
		{"proxy-chain", "127.0.0.1:80", "203.0.113.8, 127.0.0.1", "1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("VAULTDASH_TG_UPLOAD_TRUST_LOOPBACK_PROXY", tc.trust)
			req := httptest.NewRequest("GET", fmt.Sprintf("/tgBot/getTgUploadTask?id=%d", task.ID), nil)
			req.RemoteAddr = tc.peer
			req.Header.Set("X-Upload-Key", secret)
			req.Header.Set("X-Forwarded-For", "203.0.113.8")
			req.Header.Set("X-Real-IP", "203.0.113.8")
			if tc.forwarded != "" {
				req.Header.Set("X-VaultDash-Upload-IP", tc.forwarded)
			}
			out := httptest.NewRecorder()
			engine.ServeHTTP(out, req)
			var result map[string]any
			require.NoError(t, json.Unmarshal(out.Body.Bytes(), &result))
			if tc.allow {
				require.EqualValues(t, 0, result["code"], out.Body.String())
			} else {
				require.EqualValues(t, 7, result["code"], out.Body.String())
			}
		})
	}
}
