package service

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func TestDashboardCountsDuringGroupVerification(t *testing.T) {
	for _, mode := range []string{"failed", "older_success"} {
		t.Run(mode, func(t *testing.T) {
			f := newFileFixture(t)
			ctx, s, id := t.Context(), f.s, f.bot.ID
			old, legacy := time.Now().UTC().Add(-time.Hour), time.Now().UTC().Add(-2*time.Hour)
			initial, other := 5, 19
			require.NoError(t, s.db.Create(&[]model.TgBotGroup{
				{BotRecordID: id, ChatID: testChannel, Type: "channel", MemberCount: &initial, CountCurrent: true, CountAt: &old, VerifiedAt: old},
				{BotRecordID: id, ChatID: "-1234", Type: "channel", MemberCount: &other, CountCurrent: true, VerifiedAt: legacy},
			}).Error)
			q := request.TgDashboardSync{BotRecordID: id, ChatID: testChannel}
			var latest model.TgBotGroup
			// 在人数请求失败前，或第一条人数成功且第二条仍在核验时，完成一次看板同步。
			dashboard := false
			syncCount := func() {
				dashboard = true
				result, err := s.SyncTgDashboardChannel(ctx, f.bot.OwnerID, q)
				require.NoError(t, err)
				require.True(t, result.CountCurrent)
				latest, err = dashboardBinding(s.db, q)
				require.NoError(t, err)
				require.Equal(t, 52, *latest.MemberCount)
				dashboard = false
			}
			f.reply = func(method string, p map[string]any) (int, string) {
				switch method {
				case "getChat":
					return 200, fmt.Sprintf(`{"ok":true,"result":{"id":%.0f,"type":"channel","title":"同步后"}}`, p["chat_id"])
				case "getChatMemberCount":
					if dashboard {
						return 200, `{"ok":true,"result":52}`
					}
					if p["chat_id"] == float64(-1234) {
						if mode == "older_success" {
							syncCount()
						}
						return 503, ""
					}
					if mode == "failed" {
						syncCount()
						return 503, ""
					}
					return 200, `{"ok":true,"result":61}`
				}
				return 0, ""
			}
			result, err := s.SyncTgBotGroups(ctx, f.bot.OwnerID, id)
			require.NoError(t, err)
			require.Equal(t, 2, result.Verified)
			require.Len(t, result.Groups, 2)
			require.NotNil(t, latest.CountAt)
			for _, g := range result.Groups {
				require.Equal(t, "同步后", g.Title)
				require.True(t, g.VerifiedAt.After(old))
				if g.ChatID == testChannel {
					require.Equal(t, 52, *g.MemberCount)
					require.Equal(t, latest.CountAt, g.CountAt)
					require.Equal(t, mode == "older_success", g.CountCurrent)
				} else {
					require.Equal(t, other, *g.MemberCount)
					require.Equal(t, &legacy, g.CountAt)
					require.False(t, g.CountCurrent)
				}
			}
		})
	}
}

func TestDashboardMetricWaitDoesNotOverwriteNewerLowerCount(t *testing.T) {
	f := newDashboardReceiver(t)
	ctx, s, id := t.Context(), f.s, f.bot.ID
	require.NoError(t, s.db.Model(&model.TgBotGroup{}).Where("bot_record_id = ? AND chat_id = ?", id, testChannel).
		Updates(map[string]any{"member_count": 61, "count_at": time.Now().UTC().Add(-time.Hour), "count_current": true}).Error)
	require.NoError(t, s.db.Create(&model.TgChannelPost{OwnerID: f.bot.OwnerID, BotRecordID: id, ChatID: testChannel, PostID: 11, PostedAt: time.Now().UTC()}).Error)
	q := request.TgDashboardSync{BotRecordID: id, ChatID: testChannel}
	verification := false
	f.reply = func(method string, _ map[string]any) (int, string) {
		switch method {
		case "getChat":
			return 200, `{"ok":true,"result":{"id":-1001234567890,"type":"channel","title":"频道"}}`
		case "getChatMemberCount":
			if verification {
				return 200, `{"ok":true,"result":0}`
			}
			return 200, `{"ok":true,"result":52}`
		}
		return 0, ""
	}
	var verified model.TgBotGroup
	s.stats.client.Transport = testTransport(func(*http.Request) (*http.Response, error) {
		verification = true
		result, err := s.VerifyTgBotGroup(ctx, f.bot.OwnerID, id, testChannel)
		require.NoError(t, err)
		require.Len(t, result.Groups, 1)
		verified = result.Groups[0]
		require.NotNil(t, verified.MemberCount)
		require.Zero(t, *verified.MemberCount)
		return testTelegramReply(200, `[{"ID":11,"Views":8}]`)
	})
	result, err := s.SyncTgDashboardChannel(ctx, f.bot.OwnerID, q)
	require.NoError(t, err)
	require.Equal(t, 1, result.Updated)
	current, err := dashboardBinding(s.db, q)
	require.NoError(t, err)
	require.True(t, current.CountCurrent)
	require.Zero(t, *current.MemberCount)
	require.NotNil(t, verified.CountAt)
	require.Equal(t, verified.CountAt, current.CountAt)
}
