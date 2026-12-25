package service

import (
	"fmt"
	"net/http"
	"path"
	"testing"
	"testing/synctest"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/stretchr/testify/require"
)

func TestDeliveryResumeReplayAndRollback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFileFixture(t)
		f.cfg.Mode, f.cfg.MaxClaims = "page", 2
		share := f.makeSet(30)
		f.start(50, 900, share.Code)
		f.tick()
		first := f.job()
		require.True(t, first.Waiting)
		time.Sleep(5 * time.Second)

		// 续领状态提交失败时，更新号也要回滚，原消息能重试。
		db := f.s.db
		require.NoError(t, db.Exec("CREATE TRIGGER fail_resume BEFORE UPDATE OF page_start ON telegram_deliveries BEGIN SELECT RAISE(ABORT, 'resume failed'); END").Error)
		u := f.privateMessage(51, 900, "/start "+share.Code)
		_, err := f.s.handleFileDelivery(t.Context(), f.bot, f.cfg, mockToken, u)
		require.ErrorIs(t, err, errStorage)
		require.NoError(t, db.Exec("DROP TRIGGER fail_resume").Error)
		require.True(t, f.job().Waiting)
		f.start(51, 900, share.Code)
		f.tick()
		require.Equal(t, 20, f.job().SentCount)
		f.start(51, 900, share.Code)
		require.True(t, f.job().Waiting, "上一页的续领重放不能自动发下一页")

		f.start(52, 900, share.Code)
		f.tick()
		require.Equal(t, "success", f.job().Status)
		before := len(f.calls)
		for _, update := range []int64{50, 51, 52} {
			f.start(update, 900, share.Code)
		}
		require.Len(t, f.calls, before)
		require.Equal(t, first.ID, f.job().ID)
		require.NoError(t, db.First(&share, share.ID).Error)
		require.Equal(t, 1, share.Claims)
		require.Zero(t, share.Reserved)

		// 本地 Bot API 重建后的新队列允许复用原更新编号。
		f.cfg.QueueEpoch++
		f.start(51, 900, share.Code)
		require.NotEqual(t, first.ID, f.job().ID)
		f.tick()
		f.start(52, 900, share.Code)
		f.tick()
		require.Equal(t, 20, f.job().SentCount)
	})
}

func TestDeliverySingleReceiptVerification(t *testing.T) {
	f := newFileFixture(t)
	f.cfg.MaxClaims = 1
	share := f.makeSet(1)
	for i, tc := range []struct {
		method string
		result string
	}{
		{"copyMessage", `{}`},
		{"copyMessage", `{"message_id":0}`},
		{"copyMessage", `{"message_id":101,"chat":{"id":901}}`},
		{"sendVideo", `{"message_id":101}`},
		{"sendVideo", `{"message_id":101,"chat":{"id":901}}`},
	} {
		f.start(int64(50+i), 900, share.Code)
		f.reply = func(method string, _ map[string]any) (int, string) {
			if method == tc.method {
				return 200, `{"ok":true,"result":` + tc.result + "}"
			}
			if method == "copyMessage" {
				return 400, `{"ok":false,"error_code":400}`
			}
			return 0, ""
		}
		f.tick()
		job := f.job()
		require.True(t, job.Waiting && job.Reserved, "%s %s", tc.method, tc.result)
		require.Zero(t, job.SentCount)
		require.NoError(t, f.s.db.First(&share, share.ID).Error)
		require.Zero(t, share.Claims)
		require.Equal(t, 1, share.Reserved)
		before := len(f.calls)
		f.tick()
		require.Len(t, f.calls, before, "回执不明不自动重发")
	}
	f.reply = nil
	f.start(55, 900, share.Code)
	f.tick()
	require.Equal(t, "success", f.job().Status)
	require.NoError(t, f.s.db.First(&share, share.ID).Error)
	require.Equal(t, 1, share.Claims)
	require.Zero(t, share.Reserved)
}

func TestDeliveryResetWhileCheckingOrSending(t *testing.T) {
	for _, tc := range []struct {
		name, method            string
		size, delivered, claims int
	}{
		{"checking", "getChatMember", 2, 0, 0},
		{"first page", "sendMediaGroup", 12, 10, 0},
		{"last batch", "sendMediaGroup", 2, 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFileFixture(t)
			f.cfg.Mode, f.cfg.RequiredChatID, f.cfg.MaxClaims = "page", "-400", 2
			share := f.makeSet(tc.size)
			db := f.s.db
			require.NoError(t, db.Model(&share).Update("claims", 1).Error)
			f.start(51, 900, share.Code)
			f.calls = nil
			var newCode string
			f.reply = func(method string, _ map[string]any) (int, string) {
				if method == tc.method {
					reset, err := f.s.ResetTgShare(t.Context(), 10, share.ID)
					require.NoError(t, err)
					require.Equal(t, 1, reset.Claims)
					require.Equal(t, method == "sendMediaGroup", reset.Reserved == 1)
					newCode = reset.Code
				}
				return 0, ""
			}
			f.tick()
			require.NotEmpty(t, newCode)
			require.NotEqual(t, share.Code, newCode)
			if tc.delivered == 0 {
				require.NotContains(t, f.calls, "sendMediaGroup")
			}
			require.NotContains(t, f.calls, "sendMessage", "换码后不发旧按钮")
			job := f.job()
			require.Equal(t, tc.delivered, job.SentCount)
			require.False(t, job.Waiting)
			require.False(t, job.Reserved)
			require.NoError(t, db.First(&share, share.ID).Error)
			require.Equal(t, 1+tc.claims, share.Claims)
			require.Zero(t, share.Reserved)
			f.reply = nil
			f.start(52, 901, newCode)
			require.Equal(t, tc.claims == 0, f.job().Reserved)
			require.Error(t, completeFileDelivery(db, &job, ""), "同一批不能重复结算")
			require.NoError(t, db.First(&share, share.ID).Error)
			require.Equal(t, 1+tc.claims, share.Claims)
			require.Equal(t, 1-tc.claims, share.Reserved)
		})
	}
}

func TestDeliveryResetWaitingPageAndOldButton(t *testing.T) {
	f := newFileFixture(t)
	f.cfg.Mode, f.cfg.MaxClaims = "page", 1
	share := f.makeSet(12)
	f.start(50, 900, share.Code)
	f.tick()
	job := f.job()
	require.True(t, job.Waiting)
	reset, err := f.s.ResetTgShare(t.Context(), 10, share.ID)
	require.NoError(t, err)
	require.Zero(t, reset.Reserved)
	require.Equal(t, "partial", f.job().Status)
	require.False(t, f.job().Waiting)
	f.callback(51, 900, job.NoticeID, fmt.Sprintf("out:next:%s:%d", share.Code, job.ID))
	require.Equal(t, errShareUnavailable.Error(), f.payloads[len(f.payloads)-1]["text"])
	f.start(52, 900, reset.Code)
	require.NotEqual(t, job.ID, f.job().ID)
	require.True(t, f.job().Reserved)
}

const retryIn45 = `{"ok":false,"error_code":429,"parameters":{"retry_after":45}}`

func TestDeliveryMembershipLimitAndInvalidAlbum(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFileFixture(t)
		f.cfg.RequiredChatID = "-400"
		share := f.makeSet(2)
		f.start(50, 900, share.Code)
		f.calls = nil
		f.reply = func(method string, _ map[string]any) (int, string) {
			require.Equal(t, "getChatMember", method)
			return 429, retryIn45
		}
		f.tick()
		require.Equal(t, 45*time.Second, time.Until(f.job().NextAt))
		time.Sleep(44 * time.Second)
		run := func() {
			require.NoError(t, f.s.processFileDeliveries(t.Context(), f.bot, f.cfg, mockToken, make(fileDeliveryPace)))
		}
		run()
		require.Equal(t, []string{"getChatMember"}, f.calls)
		time.Sleep(time.Second)
		for i, receipt := range []string{
			`[{"message_id":1,"chat":{"id":900}}]`,
			`[{"message_id":1,"chat":{"id":900}},{"message_id":1,"chat":{"id":900}}]`,
			`[{"message_id":1,"chat":{"id":900}},{"message_id":2,"chat":{"id":901}}]`,
			`[{"message_id":1,"chat":{"id":900}},{"message_id":0,"chat":{"id":900}}]`,
		} {
			f.reply = func(method string, p map[string]any) (int, string) {
				if method == "sendMediaGroup" {
					return 200, `{"ok":true,"result":` + receipt + `}`
				}
				return 0, ""
			}
			run()
			job := f.job()
			require.True(t, job.Waiting && job.Reserved)
			require.Zero(t, job.SentCount)
			require.Contains(t, job.LastError, "未确认")
			before := len(f.calls)
			run()
			require.Len(t, f.calls, before)
			f.callback(int64(51+i), 900, job.NoticeID, fmt.Sprintf("out:next:%s:%d", share.Code, job.ID))
		}
		f.reply = nil
		run()
		require.Equal(t, 2, f.job().SentCount)
		require.NoError(t, f.s.db.First(&share, share.ID).Error)
		require.Zero(t, share.Reserved)
		require.Equal(t, 1, share.Claims)
	})
}

func TestUploadWarehouseChecksResumeAfterRateLimits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := enableUploadFixture(t)
		s, ctx := f.s, t.Context()
		a := UploadActor{OwnerID: f.bot.OwnerID, WarehouseID: f.warehouse.ID}
		first := queueDocument(t, s, a, "first", true)
		second := queueDocument(t, s, a, "next", true)
		run := func() {
			jobs := s.pendingUploads(ctx, 4)
			require.Len(t, jobs, 1)
			require.Equal(t, first, jobs[0].ID)
			require.True(t, s.claimUpload(ctx, &jobs[0]))
			s.processUploadTask(ctx, jobs[0])
		}
		for _, check := range []string{"getChat", "getChatMember"} {
			f.reply = func(method string, _ map[string]any) (int, string) {
				if method == check {
					return 429, retryIn45
				}
				return 0, ""
			}
			run()
			var job model.TgUploadTask
			require.NoError(t, s.db.First(&job, first).Error)
			require.Equal(t, "queued", job.Status)
			require.False(t, job.PendingReceipt)
			require.Zero(t, job.SentFiles)
			require.Equal(t, 45*time.Second, time.Until(job.NextAt))
			time.Sleep(44 * time.Second)
			require.Empty(t, s.pendingUploads(ctx, 4))
			time.Sleep(time.Second)
		}
		f.reply = nil
		transport := s.client.Transport
		sent := 0
		s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
			if path.Base(r.URL.Path) != "sendDocument" {
				return transport.RoundTrip(r)
			}
			sent++
			return testTelegramReply(200, `{"ok":true,"result":{"message_id":50,"chat":{"id":-123},"document":{"file_id":"doc","file_size":5}}}`)
		})
		run()
		info, err := s.GetTgUploadTask(ctx, a, first)
		require.NoError(t, err)
		require.Equal(t, "success", info.Status)
		require.Equal(t, 1, sent)
		require.Equal(t, second, s.pendingUploads(ctx, 4)[0].ID)
	})
}
