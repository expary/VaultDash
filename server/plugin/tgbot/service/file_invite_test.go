package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func TestUploadInviteLifecycle(t *testing.T) {
	f := uploadApplicationFixture(t)
	s, ctx := f.s, t.Context()
	// 首次读取前，不接受默认口令或任何带参申请。
	f.intake(f.privateMessage(1, 801, "/apply 000000"))
	first, err := s.UploadInvite(ctx, 10, f.bot.ID, false)
	require.NoError(t, err)
	require.Regexp(t, `^[0-9]{6}$`, first.Code)
	_, err = s.UploadInvite(ctx, 11, f.bot.ID, true)
	require.Error(t, err)
	other, err := NewTgBotService(s.db)
	require.NoError(t, err)
	same, err := other.UploadInvite(ctx, 10, f.bot.ID, false)
	require.NoError(t, err)
	require.Equal(t, first, same)
	next, err := other.UploadInvite(ctx, 10, f.bot.ID, true)
	require.NoError(t, err)
	require.NotEqual(t, first, next)
	for _, bad := range []string{first.Code, "12", next.Code + " 802", "1234567", "abcdef", "１２３４５６"} {
		f.intake(f.privateMessage(2, 801, "/apply "+bad))
	}
	group := f.message(3, "/apply "+next.Code)
	group.Message.From.ID = 801
	f.intake(group)
	f.intake(f.privateMessage(4, 801, "/apply@another_bot "+next.Code))
	var count int64
	require.NoError(t, s.db.Model(&model.TgUploadApplication{}).Count(&count).Error)
	require.Zero(t, count)
	require.Empty(t, f.calls)
	f.intake(f.privateMessage(5, 801, "/apply"))
	message := f.privateMessage(6, 801, "/apply "+next.Code)
	message.Message.From.FirstName = "小林"
	f.intake(message)
	f.intake(message)
	require.Equal(t, []string{"sendMessage"}, f.calls)
	require.Equal(t, "通过", f.payloads[0]["text"])
	require.Equal(t, "801", f.payloads[0]["chat_id"])
	require.NoError(t, s.db.Model(&model.TgUploadApplication{}).Count(&count).Error)
	require.Zero(t, count)
	cfg, err := s.GetTgFileConfig(ctx, 10, f.bot.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"700", "801"}, cfg.AdminIDs)
	require.True(t, cfg.UpdatedAt.Equal(f.cfg.UpdatedAt))
	require.Equal(t, f.cfg.Lease, cfg.Lease)
	require.Equal(t, f.cfg.Offset, cfg.Offset)
	require.Len(t, cfg.AdminProfiles, 1)
	require.Equal(t, "小林", cfg.AdminProfiles[0].Name)
	f.intake(f.privateMessage(7, 802, "/apply@demo_files_bot "+next.Code))
	require.Len(t, f.calls, 2)
	require.Equal(t, "802", f.payloads[1]["chat_id"])
	remove := request.RemoveTgUploadAdminReq{BotRecordID: f.bot.ID, UserID: "801"}
	require.Error(t, s.RemoveTgUploadAdmin(ctx, 11, remove))
	require.NoError(t, s.RemoveTgUploadAdmin(ctx, 10, remove))
	require.NoError(t, s.RemoveTgUploadAdmin(ctx, 10, remove))
	cfg, err = s.GetTgFileConfig(ctx, 10, f.bot.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"700", "802"}, cfg.AdminIDs)
	require.True(t, cfg.UpdatedAt.Equal(f.cfg.UpdatedAt))
	require.Equal(t, f.cfg.Offset, cfg.Offset)
	same, err = s.UploadInvite(ctx, 10, f.bot.ID, false)
	require.NoError(t, err)
	require.Equal(t, next, same)
	require.Len(t, f.calls, 2)
}

func TestUploadInviteLimitsAndLeadingZero(t *testing.T) {
	f := uploadApplicationFixture(t)
	s, ctx := f.s, t.Context()
	// 使用固定测试种子覆盖前导零，不依赖随机抽样命中。
	seed := model.TgUploadInvite{OwnerID: 10, BotRecordID: f.bot.ID}
	for i := 0; i < 1000; i++ {
		seed.Seed = []byte(fmt.Sprintf("%032d", i))
		if strings.HasPrefix(s.uploadInviteCode(seed), "0") {
			break
		}
	}
	require.NoError(t, s.db.Create(&seed).Error)
	one, err := s.UploadInvite(ctx, 10, f.bot.ID, false)
	require.NoError(t, err)
	require.Regexp(t, `^0[0-9]{5}$`, one.Code)
	wrong := "1" + one.Code[1:]
	for i := 0; i < 5; i++ {
		f.intake(f.privateMessage(int64(i+1), 801, "/apply "+wrong))
	}
	f.intake(f.privateMessage(6, 801, "/apply "+one.Code))
	require.Empty(t, f.calls)
	f.intake(f.privateMessage(7, 802, "/apply "+one.Code))
	require.Len(t, f.calls, 1)
	// 到期仅解除试错限制，原码继续有效。
	require.NoError(t, s.db.Model(&seed).UpdateColumn("window_start", time.Now().Add(-11*time.Minute)).Error)
	f.intake(f.privateMessage(8, 801, "/apply "+one.Code))
	require.Len(t, f.calls, 2)
	for n := 0; n < 30; n++ {
		f.intake(f.privateMessage(int64(10+n), int64(900+n), "/apply "+wrong))
	}
	f.intake(f.privateMessage(50, 850, "/apply "+one.Code))
	require.Len(t, f.calls, 2)
	next, err := s.UploadInvite(ctx, 10, f.bot.ID, true)
	require.NoError(t, err)
	f.intake(f.privateMessage(51, 850, "/apply "+next.Code))
	require.Len(t, f.calls, 3)
	var stored model.TgUploadInvite
	require.NoError(t, s.db.First(&stored).Error)
	require.Empty(t, stored.Failures)
	raw, err := json.Marshal(stored)
	require.NoError(t, err)
	require.JSONEq(t, "{}", string(raw))
}

func TestUploadAdminProfileBackfillAndScope(t *testing.T) {
	f := uploadApplicationFixture(t)
	s, ctx := f.s, t.Context()
	application := model.TgUploadApplication{OwnerID: 10, BotRecordID: f.bot.ID, UserID: "812", Name: "新用户"}
	require.NoError(t, s.db.Create(&application).Error)
	require.NoError(t, BackfillUploadProfiles(s.db))
	for _, id := range []string{"700", "812"} {
		require.NoError(t, s.db.Model(&model.TgFileUploader{}).Where("owner_id=10 AND user_id=?", id).UpdateColumns(map[string]any{"avatar": []byte("photo-" + id), "avatar_key": "internal"}).Error)
		require.NoError(t, s.db.Create(&model.TgFileUploader{OwnerID: 11, BotRecordID: f.bot.ID, UserID: id, Avatar: []byte("wrong owner")}).Error)
		require.NoError(t, s.db.Create(&model.TgFileUploader{OwnerID: 10, BotRecordID: f.bot.ID + 1, UserID: id, Avatar: []byte("wrong bot")}).Error)
	}
	require.NoError(t, BackfillUploadProfiles(s.db))
	cfg, err := s.GetTgFileConfig(ctx, 10, f.bot.ID)
	require.NoError(t, err)
	require.Len(t, cfg.AdminProfiles, 1)
	require.Equal(t, []byte("photo-700"), cfg.AdminProfiles[0].Avatar)
	rows, total, err := s.GetTgUploadApplicationList(ctx, 10, request.TgFileSearch{BotRecordID: f.bot.ID})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, []byte("photo-812"), rows[0].Avatar)
	_, err = s.ReviewTgUploadApplication(ctx, 10, request.ReviewTgUploadApplicationReq{BotRecordID: f.bot.ID, ID: application.ID, Decision: "allow"})
	require.NoError(t, err)
	cfg, err = s.GetTgFileConfig(ctx, 10, f.bot.ID)
	require.NoError(t, err)
	require.Len(t, cfg.AdminProfiles, 2)
	require.NoError(t, s.db.Create(&model.TgResource{OwnerID: 10, BotRecordID: f.bot.ID, WarehouseID: f.warehouse.ID, UploaderID: "700"}).Error)
	for _, id := range []string{"700", "812"} {
		require.NoError(t, s.RemoveTgUploadAdmin(ctx, 10, request.RemoveTgUploadAdminReq{BotRecordID: f.bot.ID, UserID: id}))
	}
	var users []model.TgFileUploader
	require.NoError(t, s.db.Where("owner_id=10 AND bot_record_id=?", f.bot.ID).Find(&users).Error)
	require.Len(t, users, 1)
	require.Equal(t, "700", users[0].UserID)
	require.Equal(t, []byte("photo-700"), users[0].Avatar)
}

func TestUploadInviteMessageOrderAndScope(t *testing.T) {
	f := uploadApplicationFixture(t)
	ctx, s := t.Context(), f.s
	code, err := s.UploadInvite(ctx, 10, f.bot.ID, false)
	require.NoError(t, err)
	require.NoError(t, s.CreateTgBot(ctx, 10, request.TgBotInfo{SealedToken: seal(t, s, "987654321:TEST_ONLY_abcdefghijklmnop")}))
	var other model.TgBot
	require.NoError(t, s.db.Where("id <> ?", f.bot.ID).First(&other).Error)
	otherCfg := model.TgFileConfig{OwnerID: 10, BotRecordID: other.ID, Enabled: true, Mode: "all"}
	require.NoError(t, s.db.Create(&otherCfg).Error)
	joined, err := s.joinFileUpload(ctx, other, fileUser{ID: 850}, code.Code)
	require.NoError(t, err)
	require.False(t, joined)
	batch := func(updates ...fileUpdate) {
		var messages []json.RawMessage
		for _, u := range updates {
			raw, e := json.Marshal(u)
			require.NoError(t, e)
			messages = append(messages, raw)
		}
		require.NoError(t, s.processFileBatch(ctx, f.bot, &f.cfg, mockToken, messages))
	}
	batch(f.privateMessage(1, 850, "/apply "+code.Code), f.privateMessage(2, 850, "/help"))
	require.Equal(t, "通过", f.payloads[0]["text"])
	require.Contains(t, f.payloads[1]["text"], "/new")
	require.NoError(t, s.RemoveTgUploadAdmin(ctx, 10, request.RemoveTgUploadAdminReq{BotRecordID: f.bot.ID, UserID: "850"}))
	batch(f.privateMessage(3, 850, "/help"))
	require.NotContains(t, f.payloads[2]["text"], "/new")
	require.EqualValues(t, 4, f.cfg.Offset)
}
