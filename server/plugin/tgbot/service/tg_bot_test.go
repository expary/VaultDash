package service

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	common "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/nacl/box"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testStore(t *testing.T) *TgBotService {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("VAULTDASH_BOT_KEY_FILE", filepath.Join(dir, "private", "tgbot.key"))
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "test.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { conn.Close() })
	require.NoError(t, db.AutoMigrate(&model.TgBot{}, &model.TgBotGroup{}))
	require.NoError(t, db.AutoMigrate(model.FileModels()...))
	s, err := NewTgBotService(db)
	require.NoError(t, err)
	return s
}

// Match the envelope sent by the browser using only synthetic test data.
func seal(t *testing.T, s *TgBotService, token string) string {
	t.Helper()
	recipient, err := base64.StdEncoding.DecodeString(s.GetTgBotPublicKey())
	require.NoError(t, err)
	pub, secret, err := box.GenerateKey(rand.Reader)
	require.NoError(t, err)
	var nonce [24]byte
	_, err = rand.Read(nonce[:])
	require.NoError(t, err)
	prefix := append(pub[:], nonce[:]...)
	return base64.StdEncoding.EncodeToString(box.Seal(prefix, []byte(token), &nonce, (*[32]byte)(recipient), secret))
}

const mockToken = "123456789:TEST_ONLY_abcdefghijklmnop"

func TestBotStorageAndIsolation(t *testing.T) {
	ctx, s := t.Context(), testStore(t)
	input := request.TgBotInfo{Name: "  订单_通知 ", Note: "  运营  ", SealedToken: seal(t, s, mockToken)}
	require.NoError(t, s.CreateTgBot(ctx, 1, input))
	require.ErrorIs(t, s.CreateTgBot(ctx, 1, input), errDuplicate)
	require.NoError(t, s.CreateTgBot(ctx, 2, input))
	second := request.TgBotInfo{SealedToken: seal(t, s, "987654321:TEST_ONLY_abcdefghijklmnop")}
	require.NoError(t, s.CreateTgBot(ctx, 1, second))
	var first model.TgBot
	require.NoError(t, s.db.Where("owner_id = ? AND bot_id = ?", 1, "123456789").First(&first).Error)
	require.Equal(t, "订单_通知", first.Name)
	require.Equal(t, "运营", first.Note)
	require.NotContains(t, string(first.SealedToken), "TEST_ONLY")
	require.Equal(t, input.SealedToken, base64.StdEncoding.EncodeToString(first.SealedToken))
	data, err := json.Marshal(first)
	require.NoError(t, err)
	for _, secret := range []string{"ownerId", "sealedToken", input.SealedToken, "TEST_ONLY"} {
		require.NotContains(t, string(data), secret)
	}
	for keyword, want := range map[string]int64{"": 2, "运营": 1, "_": 1, "%": 0, "45678": 1, "Bot 987654321": 1} {
		list, total, err := s.GetTgBotList(ctx, 1, request.TgBotSearch{PageInfo: common.PageInfo{Keyword: keyword, Page: 1, PageSize: 1}})
		require.NoError(t, err)
		require.Equal(t, want, total, keyword)

		require.LessOrEqual(t, len(list), 1)
		for _, row := range list {
			require.Empty(t, row.SealedToken)
			require.Zero(t, row.OwnerID)
		}
	}
	require.ErrorIs(t, s.UpdateTgBot(ctx, 2, first.ID, request.TgBotInfo{Name: "跨账号"}), errMissing)
	require.ErrorIs(t, s.DeleteTgBot(ctx, 2, first.ID), errMissing)
	require.Error(t, s.UpdateTgBot(ctx, 1, first.ID, second))
	require.NoError(t, s.UpdateTgBot(ctx, 1, first.ID, request.TgBotInfo{Name: "改名"}))
	var updated model.TgBot
	require.NoError(t, s.db.First(&updated, first.ID).Error)
	require.Equal(t, first.SealedToken, updated.SealedToken)
	require.Equal(t, "改名", updated.Name)
	require.Empty(t, updated.Note)
	input.SealedToken = seal(t, s, mockToken+"_rotated")
	require.NoError(t, s.UpdateTgBot(ctx, 1, first.ID, input))
	require.NoError(t, s.db.First(&updated, first.ID).Error)
	require.Equal(t, input.SealedToken, base64.StdEncoding.EncodeToString(updated.SealedToken))
	require.NoError(t, s.DeleteTgBot(ctx, 1, first.ID))
	require.ErrorIs(t, s.db.Unscoped().First(&model.TgBot{}, first.ID).Error, gorm.ErrRecordNotFound)
	require.NoError(t, s.CreateTgBot(ctx, 1, input))
}

func TestKeyPersistenceAndValidation(t *testing.T) {
	ctx, s := t.Context(), testStore(t)
	key, err := keyPath()
	require.NoError(t, err)
	info, err := os.Stat(key)
	require.NoError(t, err)
	require.Zero(t, info.Mode().Perm()&0077)
	encoded := seal(t, s, mockToken)
	damaged, err := base64.StdEncoding.DecodeString(encoded)
	require.NoError(t, err)
	damaged[len(damaged)-1] ^= 1
	for _, bad := range []string{"", "invalid", seal(t, s, "123:short"), base64.StdEncoding.EncodeToString(damaged), base64.StdEncoding.EncodeToString(make([]byte, 100))} {
		require.ErrorIs(t, s.CreateTgBot(ctx, 1, request.TgBotInfo{SealedToken: bad}), errToken)
	}
	require.Error(t, s.CreateTgBot(ctx, 1, request.TgBotInfo{Note: mockToken, SealedToken: encoded}))
	require.Error(t, s.CreateTgBot(ctx, 1, request.TgBotInfo{Name: mockToken, SealedToken: encoded}))
	require.NoError(t, s.CreateTgBot(ctx, 1, request.TgBotInfo{SealedToken: encoded}))
	restarted, err := NewTgBotService(s.db)
	require.NoError(t, err)
	require.Equal(t, s.GetTgBotPublicKey(), restarted.GetTgBotPublicKey())
	id, _, err := restarted.parseToken(encoded)
	require.NoError(t, err)
	require.Equal(t, "123456789", id)
	require.NoError(t, os.Remove(key))
	_, err = NewTgBotService(s.db)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.NoFileExists(t, key)
}
