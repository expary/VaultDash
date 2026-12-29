package service

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func enableUploadFixture(t *testing.T) *fileFixture {
	t.Helper()
	f := newFileFixture(t)
	require.NoError(t, f.s.db.Create(&f.cfg).Error)
	return f
}

func uploadItems(name string, contents []byte) []request.TgUploadFileReq {
	digest := sha256.Sum256(contents)
	return []request.TgUploadFileReq{{FileName: name, FileSize: int64(len(contents)), SHA256: hex.EncodeToString(digest[:])}}
}

func TestUploadPrefixAndKeyAuthorization(t *testing.T) {
	for _, address := range []string{"127.0.0.1", "10.0.0.0/8", "172.16.4.0/24", "192.168.1.8", "::1", "fd12:3456::/48", "203.0.113.7", "203.0.113.128/25", "2001:db8::/32", "::ffff:203.0.113.7", "::ffff:203.0.113.0/120", "0.0.0.0/0", "::/0"} {
		_, ok := uploadPrefix(address)
		require.Truef(t, ok, "%s should be a permitted upload prefix", address)
	}
	for _, address := range []string{"0.0.0.0", "::", "ff00::/8", "224.0.0.1", "fe80::1", "fe80::1%eth0", "example.com", "http://203.0.113.1", "203.0.113.1:9033", "203.0.113.0/33", "not-an-ip"} {
		_, ok := uploadPrefix(address)
		require.Falsef(t, ok, "%s should not be a permitted upload prefix", address)
	}

	f := enableUploadFixture(t)
	secret := "vd_" + strings.Repeat("a", 64)
	digest := sha256.Sum256([]byte(secret))
	key := model.TgUploadKey{
		OwnerID: f.bot.OwnerID, BotRecordID: f.bot.ID, WarehouseID: f.warehouse.ID,
		Name: "ingest", Digest: hex.EncodeToString(digest[:]),
		AllowedIPs: []string{"10.20.0.0/16", "127.0.0.1/32", "203.0.113.128/25", "2001:db8:1::/48"},
	}
	require.NoError(t, f.s.CreateTgUploadKey(t.Context(), f.bot.OwnerID, request.TgUploadKeyReq{
		WarehouseID: key.WarehouseID, Name: key.Name, Digest: key.Digest, AllowedIPs: key.AllowedIPs,
	}))
	require.NoError(t, f.s.db.First(&key).Error)

	for _, address := range []string{"10.20.1.9", "127.0.0.1", "203.0.113.129", "::ffff:203.0.113.129", "2001:db8:1::9"} {
		got, ok := f.s.AuthorizeUpload(t.Context(), secret, netip.MustParseAddr(address))
		require.True(t, ok, address)
		require.Equal(t, key.ID, got.ID)
	}
	for _, tc := range []struct {
		secret string
		ip     string
	}{
		{secret, "10.21.0.1"},
		{secret, "203.0.113.127"},
		{secret, "2001:db8:2::9"},
		{secret, "0.0.0.0"},
		{"vd_" + strings.Repeat("b", 64), "10.20.1.9"},
		{"", "10.20.1.9"},
		{"vd_" + strings.Repeat("a", 63), "10.20.1.9"},
	} {
		_, ok := f.s.AuthorizeUpload(t.Context(), tc.secret, netip.MustParseAddr(tc.ip))
		require.Falsef(t, ok, "secret %q from %s should be rejected", tc.secret, tc.ip)
	}

	revoked := time.Now().UTC()
	require.NoError(t, f.s.db.Model(&key).Update("revoked_at", revoked).Error)
	_, ok := f.s.AuthorizeUpload(t.Context(), secret, netip.MustParseAddr("10.20.1.9"))
	require.False(t, ok, "revoked keys must stop authorizing requests")
}

func TestCreateTgUploadTaskIdempotencyAndOwnerScope(t *testing.T) {
	f := enableUploadFixture(t)
	contents := []byte("sample document")
	in := request.TgUploadReq{
		WarehouseID: f.warehouse.ID,
		RequestID:   "request-001",
		Title:       "sample",
		Items:       uploadItems("sample.txt", contents),
	}
	actor := UploadActor{OwnerID: f.bot.OwnerID}

	first, err := f.s.CreateTgUploadTask(t.Context(), actor, in)
	require.NoError(t, err)
	require.Equal(t, "receiving", first.Status)
	require.Equal(t, "chunk", first.Source)
	require.Len(t, first.Files, 1)
	require.Equal(t, int64(len(contents)), first.Files[0].FileSize)

	repeated, err := f.s.CreateTgUploadTask(t.Context(), actor, in)
	require.NoError(t, err)
	require.Equal(t, first.ID, repeated.ID, "identical request IDs should return their original task")
	var taskCount, fileCount int64
	require.NoError(t, f.s.db.Model(&model.TgUploadTask{}).Count(&taskCount).Error)
	require.NoError(t, f.s.db.Model(&model.TgUploadFile{}).Count(&fileCount).Error)
	require.EqualValues(t, 1, taskCount)
	require.EqualValues(t, 1, fileCount)

	conflict := in
	conflict.Title = "different manifest"
	_, err = f.s.CreateTgUploadTask(t.Context(), actor, conflict)
	require.Error(t, err, "reusing a request ID with a different manifest must fail")

	_, err = f.s.CreateTgUploadTask(t.Context(), UploadActor{OwnerID: 11}, in)
	require.ErrorIs(t, err, errUploadAccess, "another owner cannot create a task in this warehouse")
	_, err = f.s.GetTgUploadTask(t.Context(), UploadActor{OwnerID: 11}, first.ID)
	require.ErrorIs(t, err, errUploadAccess, "another owner cannot read this task")
}

func TestCannotDisableWarehouseWithActiveUploadTask(t *testing.T) {
	f := enableUploadFixture(t)
	_, err := f.s.CreateTgUploadTask(t.Context(), UploadActor{OwnerID: f.bot.OwnerID}, request.TgUploadReq{
		WarehouseID: f.warehouse.ID,
		RequestID:   "disable-warehouse-active-upload",
		Items:       uploadItems("pending.bin", []byte("pending")),
	})
	require.NoError(t, err)

	// Disabling the file receiver releases the default-warehouse association,
	// leaving the active upload task as the reason the warehouse must stay enabled.
	require.NoError(t, f.s.db.Model(&f.cfg).Update("enabled", false).Error)
	err = f.s.UpdateTgWarehouse(t.Context(), f.bot.OwnerID, request.TgWarehouseReq{
		ID:          f.warehouse.ID,
		BotRecordID: f.bot.ID,
		ChatID:      f.warehouse.ChatID,
		Name:        f.warehouse.Name,
		Enabled:     false,
	})
	require.EqualError(t, err, "请先完成或取消仓库的上传任务")

	var current model.TgWarehouse
	require.NoError(t, f.s.db.First(&current, f.warehouse.ID).Error)
	require.True(t, current.Enabled, "warehouse should remain enabled while a task is active")
}

func TestUploadTgFileChunkResumeAndOffsetValidation(t *testing.T) {
	f := enableUploadFixture(t)
	contents := []byte("abcdefgh")
	task, err := f.s.CreateTgUploadTask(t.Context(), UploadActor{OwnerID: f.bot.OwnerID}, request.TgUploadReq{
		WarehouseID: f.warehouse.ID,
		RequestID:   "chunk-resume-001",
		Items:       uploadItems("chunk.bin", contents),
	})
	require.NoError(t, err)
	actor := UploadActor{OwnerID: f.bot.OwnerID}
	uploadChunk := func(offset int64, data string) (int64, error) {
		t.Helper()
		return f.s.UploadTgFileChunk(t.Context(), actor, request.TgUploadChunkReq{ID: task.ID, Position: 1, Offset: offset}, strings.NewReader(data))
	}

	got, err := uploadChunk(0, "abcd")
	require.NoError(t, err)
	require.EqualValues(t, 4, got)

	// A client that lost the acknowledgment can safely repeat identical data.
	got, err = uploadChunk(0, "abcd")
	require.NoError(t, err)
	require.EqualValues(t, 4, got)
	got, err = uploadChunk(0, "abce")
	require.Error(t, err, "a repeated offset must match already staged bytes")
	require.EqualValues(t, 4, got)
	got, err = uploadChunk(5, "f")
	require.Error(t, err, "gaps in the received byte range are not allowed")
	require.EqualValues(t, 4, got)
	got, err = uploadChunk(4, "efghi")
	require.Error(t, err, "a chunk cannot exceed the declared file size")
	require.EqualValues(t, 4, got)

	got, err = uploadChunk(4, "efgh")
	require.NoError(t, err)
	require.EqualValues(t, int64(len(contents)), got)

	got, err = f.s.UploadTgFileChunk(t.Context(), UploadActor{OwnerID: 11}, request.TgUploadChunkReq{ID: task.ID, Position: 1, Offset: 0}, strings.NewReader("x"))
	require.Error(t, err, "another owner cannot append to this task")
	require.Zero(t, got)

	var savedTask model.TgUploadTask
	var savedFile model.TgUploadFile
	require.NoError(t, f.s.db.First(&savedTask, task.ID).Error)
	require.NoError(t, f.s.db.Where("task_id = ? AND position = ?", task.ID, 1).Take(&savedFile).Error)
	require.EqualValues(t, len(contents), savedTask.Received)
	require.EqualValues(t, len(contents), savedFile.Received)
	staged, err := os.ReadFile(filepath.Join(f.s.uploads.taskDir(task.ID), "1.part"))
	require.NoError(t, err)
	require.Equal(t, contents, staged)

	err = f.s.ChangeTgUploadTask(t.Context(), actor, request.TgUploadAction{ID: task.ID}, "complete")
	require.NoError(t, err)
	require.NoError(t, f.s.db.First(&savedTask, task.ID).Error)
	require.Equal(t, "queued", savedTask.Status)

	file, err := os.Open(f.s.uploads.staged(savedFile))
	require.NoError(t, err)
	defer file.Close()
	readBack, err := io.ReadAll(file)
	require.NoError(t, err)
	require.Equal(t, contents, readBack)
}

func TestUploadQueriesHideUnavailableLink(t *testing.T) {
	f := enableUploadFixture(t)
	ctx, db := t.Context(), f.s.db
	share := f.makeSet(1)
	actor := UploadActor{OwnerID: f.bot.OwnerID, WarehouseID: f.warehouse.ID}
	task := model.TgUploadTask{OwnerID: actor.OwnerID, BotRecordID: f.bot.ID, WarehouseID: f.warehouse.ID, RequestID: "link", Status: "success", AutoShare: true, ResourceID: share.ResourceID, ShareID: share.ID}
	require.NoError(t, db.Create(&task).Error)
	// 同一合集的其他可用分享不能替代本次上传创建的分享。
	_, err := createDefaultShare(db, f.cfg, share.ResourceID)
	require.NoError(t, err)
	check := func(want string) {
		t.Helper()
		got, err := f.s.GetTgUploadTask(ctx, actor, task.ID)
		require.NoError(t, err)
		require.Equal(t, task.ResourceID, got.ResourceID)
		require.Equal(t, want, got.ShareURL)
		q := request.TgFileSearch{WarehouseID: f.warehouse.ID}
		q.Page, q.PageSize = 1, 10
		rows, total, err := f.s.GetTgUploadTaskList(ctx, actor.OwnerID, q)
		require.NoError(t, err)
		require.EqualValues(t, 1, total)
		require.Len(t, rows, 1)
		require.Equal(t, want, rows[0].ShareURL)
	}
	check(shareURL(f.bot.Username, share.Code))
	reset, err := f.s.ResetTgShare(ctx, actor.OwnerID, share.ID)
	require.NoError(t, err)
	check(reset.URL)
	require.NoError(t, db.Model(&share).Update("expires_at", time.Now().UTC().Add(-time.Minute)).Error)
	check("")
	require.NoError(t, db.Model(&share).Updates(map[string]any{"expires_at": nil, "max_claims": 1, "claims": 1}).Error)
	check("")
	require.NoError(t, db.Model(&share).Update("max_claims", 2).Error)
	check(reset.URL)
	resource := db.Model(&model.TgResource{}).Where("id = ?", share.ResourceID)
	require.NoError(t, resource.Update("status", "paused").Error)
	check("")
	require.NoError(t, resource.Update("status", "ready").Error)
	check(reset.URL)
	require.NoError(t, db.Model(&f.warehouse).Update("enabled", false).Error)
	check("")
	require.NoError(t, db.Model(&f.warehouse).Update("enabled", true).Error)
	check(reset.URL)
	require.NoError(t, db.Model(&share).Update("enabled", false).Error)
	check("")
}
