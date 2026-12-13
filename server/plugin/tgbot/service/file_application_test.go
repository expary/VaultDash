package service

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func uploadApplicationFixture(t *testing.T) *fileFixture {
	t.Helper()
	f := newFileFixture(t)
	start, until := time.Now().UTC().Add(-time.Minute), time.Now().UTC().Add(time.Minute)
	f.cfg.Lease, f.cfg.LeaseUntil, f.cfg.StartedAt, f.cfg.Offset = "active", &until, &start, 1
	require.NoError(t, f.s.db.Create(&f.cfg).Error)
	return f
}

func TestHiddenUploadApplication(t *testing.T) {
	f := uploadApplicationFixture(t)
	ctx, s := t.Context(), f.s
	process := func(u fileUpdate) {
		t.Helper()
		raw, err := json.Marshal(u)
		require.NoError(t, err)
		require.NoError(t, s.processFileBatch(ctx, f.bot, &f.cfg, mockToken, []json.RawMessage{raw}))
	}
	group := f.message(1, "/apply")
	group.Message.From.ID = 811
	process(group)
	process(f.message(2, "/apply@demo_files_bot"))
	process(f.privateMessage(3, 700, "/apply"))
	process(f.privateMessage(4, 801, "/apply@other_bot"))
	invalid := f.privateMessage(5, 802, "/apply")
	invalid.Message.From.IsBot = true
	process(invalid)
	invalid = f.privateMessage(6, 803, "/apply")
	invalid.Message.From.ID = 804
	process(invalid)
	u := f.privateMessage(7, 805, "/apply 999")
	u.Message.From.FirstName, u.Message.From.Username = "申请人", "applicant_a"
	process(u)
	process(f.privateMessage(8, 805, "/apply"))
	require.Empty(t, f.calls)
	q := request.TgFileSearch{BotRecordID: f.bot.ID}
	rows, total, err := s.GetTgUploadApplicationList(ctx, 10, q)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, rows, 1)
	require.Equal(t, "805", rows[0].UserID)
	require.Equal(t, "申请人", rows[0].Name)
	require.Equal(t, "applicant_a", rows[0].Username)
	require.Equal(t, []string{"700"}, f.cfg.AdminIDs)
	warehouses, _, err := s.GetTgWarehouseList(ctx, 10, q)
	require.NoError(t, err)
	require.Len(t, warehouses, 1)
	require.EqualValues(t, 1, warehouses[0].PendingApplications)
	_, _, err = s.GetTgUploadApplicationList(ctx, 11, q)
	require.Error(t, err)
	_, _, err = s.GetTgUploadApplicationList(ctx, 10, request.TgFileSearch{})
	require.Error(t, err)
	allow := request.ReviewTgUploadApplicationReq{ID: rows[0].ID, BotRecordID: f.bot.ID, Decision: "allow"}
	_, err = s.ReviewTgUploadApplication(ctx, 11, allow)
	require.Error(t, err)
	wrong := allow
	wrong.BotRecordID++
	_, err = s.ReviewTgUploadApplication(ctx, 10, wrong)
	require.Error(t, err)
	require.Empty(t, f.calls)
	result, err := s.ReviewTgUploadApplication(ctx, 10, allow)
	require.NoError(t, err)
	require.True(t, result.Notified)
	require.Equal(t, []string{"700", "805"}, result.AdminIDs)
	_, err = s.ReviewTgUploadApplication(ctx, 10, allow)
	require.Error(t, err)
	require.Equal(t, []string{"sendMessage"}, f.calls)
	require.Equal(t, "805", f.payloads[0]["chat_id"])
	require.Equal(t, "通过", f.payloads[0]["text"])
	cfg, err := s.GetTgFileConfig(ctx, 10, f.bot.ID)
	require.NoError(t, err)
	require.Equal(t, result.AdminIDs, cfg.AdminIDs)
	require.Equal(t, f.cfg.Offset, cfg.Offset)
	require.True(t, f.cfg.UpdatedAt.Equal(cfg.UpdatedAt))
	require.Equal(t, f.cfg.Lease, cfg.Lease)
	require.True(t, f.cfg.LeaseUntil.Equal(*cfg.LeaseUntil))
	process(f.privateMessage(9, 805, "/apply"))
	require.Len(t, f.calls, 1)
	_, total, err = s.GetTgUploadApplicationList(ctx, 10, q)
	require.NoError(t, err)
	require.Zero(t, total)
	process(f.privateMessage(10, 805, "/new 资料"))
	var draft model.TgFileDraft
	require.NoError(t, s.db.First(&draft).Error)
	require.Equal(t, "805", draft.UserID)
}

func TestUploadApplicationRejectAndReapply(t *testing.T) {
	f := uploadApplicationFixture(t)
	ctx := t.Context()
	f.intake(f.privateMessage(1, 801, "/apply"))
	var first model.TgUploadApplication
	require.NoError(t, f.s.db.First(&first).Error)
	input := request.ReviewTgUploadApplicationReq{ID: first.ID, BotRecordID: f.bot.ID, Decision: "reject"}
	result, err := f.s.ReviewTgUploadApplication(ctx, 10, input)
	require.NoError(t, err)
	require.False(t, result.Notified)
	require.Equal(t, []string{"700"}, result.AdminIDs)
	f.intake(f.privateMessage(2, 801, "/apply"))
	var second model.TgUploadApplication
	require.NoError(t, f.s.db.First(&second).Error)
	require.NotEqual(t, first.ID, second.ID)
	input.Decision = "allow"
	_, err = f.s.ReviewTgUploadApplication(ctx, 10, input)
	require.Error(t, err)
	require.Empty(t, f.calls)
	f.reply = func(string, map[string]any) (int, string) { return 403, `{"ok":false,"error_code":403}` }
	input.ID = second.ID
	result, err = f.s.ReviewTgUploadApplication(ctx, 10, input)
	require.NoError(t, err)
	require.False(t, result.Notified)
	cfg, err := f.s.GetTgFileConfig(ctx, 10, f.bot.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"700", "801"}, cfg.AdminIDs)
	f.intake(f.privateMessage(3, 801, "/apply")) // 旧的工作线程仍持有旧名单
	require.Equal(t, []string{"sendMessage"}, f.calls)
	var pending int64
	require.NoError(t, f.s.db.Model(&model.TgUploadApplication{}).Count(&pending).Error)
	require.Zero(t, pending)
}

func TestUploadApplicationManualEdit(t *testing.T) {
	f := uploadApplicationFixture(t)
	ctx := t.Context()
	f.intake(f.privateMessage(1, 801, "/apply"))
	var row model.TgUploadApplication
	require.NoError(t, f.s.db.First(&row).Error)
	input := request.TgFileConfigReq{BotRecordID: f.bot.ID, Mode: "all", PreviousAdminIDs: []string{"700"}}
	for i := 1; i <= 100; i++ {
		input.AdminIDs = append(input.AdminIDs, strconv.Itoa(i))
	}
	_, err := f.s.UpdateTgFileConfig(ctx, 10, input)
	require.NoError(t, err)
	allow := request.ReviewTgUploadApplicationReq{ID: row.ID, BotRecordID: f.bot.ID, Decision: "allow"}
	_, err = f.s.ReviewTgUploadApplication(ctx, 10, allow)
	require.ErrorContains(t, err, "100")
	require.NoError(t, f.s.db.First(&row).Error)
	stale := input
	stale.AdminIDs = []string{"700"}
	_, err = f.s.UpdateTgFileConfig(ctx, 10, stale)
	require.ErrorContains(t, err, "已变更")
	cfg, err := f.s.UpdateTgFileConfig(ctx, 10, request.TgFileConfigReq{BotRecordID: f.bot.ID, Mode: "all"})
	require.NoError(t, err)
	require.Equal(t, input.AdminIDs, cfg.AdminIDs)
	input.PreviousAdminIDs, input.AdminIDs = cfg.AdminIDs, []string{"801"}
	_, err = f.s.UpdateTgFileConfig(ctx, 10, input)
	require.NoError(t, err)
	_, err = f.s.ReviewTgUploadApplication(ctx, 10, allow)
	require.ErrorContains(t, err, "已处理")
	require.Empty(t, f.calls)
}
