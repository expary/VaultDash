package service

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func groupStore(t *testing.T) (*TgBotService, uint) {
	t.Helper()
	s := testStore(t)
	require.NoError(t, s.CreateTgBot(t.Context(), 10, request.TgBotInfo{SealedToken: seal(t, s, mockToken)}))
	var bot model.TgBot
	require.NoError(t, s.db.First(&bot).Error)
	return s, bot.ID
}

func testTelegramReply(code int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestGroupDiscoveryAndIsolation(t *testing.T) {
	ctx := t.Context()
	s, id := groupStore(t)
	webhook := true
	calls := 0
	s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "127.0.0.1:8081", r.URL.Host)
		input, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		switch r.URL.Path {
		case "/bot" + mockToken + "/getWebhookInfo":
			if webhook {
				return testTelegramReply(200, `{"ok":true,"result":{"url":"https://example.invalid/private-webhook"}}`)
			}
			return testTelegramReply(200, `{"ok":true,"result":{"url":"","pending_update_count":5}}`)
		case "/bot" + mockToken + "/getUpdates":
			require.JSONEq(t, `{"timeout":0,"limit":100}`, string(input))
			return testTelegramReply(200, `{"ok":true,"result":[{"my_chat_member":{"chat":{"id":-1009876543210,"type":"supergroup"}}},{"message":{"chat":{"id":-1009876543210,"type":"supergroup"},"text":"private content"}},{"message":{"chat":{"id":1,"type":"private"}}},{"message":{"chat":{"id":-2,"type":"private"}}},{"edited_message":{"chat":{"id":-33,"type":"group"}}}]}`)
		case "/bot" + mockToken + "/getChat":
			if string(input) == `{"chat_id":-33}` {
				return testTelegramReply(403, `{"ok":false,"error_code":403}`)
			}
			require.JSONEq(t, `{"chat_id":-1009876543210}`, string(input))
			return testTelegramReply(200, `{"ok":true,"result":{"id":-1009876543210,"type":"supergroup","title":"活动群","username":"example_group"}}`)
		case "/bot" + mockToken + "/getChatMemberCount":
			return testTelegramReply(200, `{"ok":true,"result":26}`)
		case "/bot" + mockToken + "/getChatMember":
			require.JSONEq(t, `{"chat_id":-1009876543210,"user_id":123456789}`, string(input))
			return testTelegramReply(200, `{"ok":true,"result":{"status":"administrator","is_anonymous":true,"can_restrict_members":false,"can_pin_messages":true,"can_edit_messages":true,"can_manage_chat":true,"user":{"id":123456789}}}`)
		default:
			t.Fatal("unexpected request")
		}
		return nil, nil
	})
	_, err := s.GetTgBotGroupList(ctx, 20, id)
	require.ErrorIs(t, err, errMissing)
	_, err = s.SyncTgBotGroups(ctx, 20, id)
	require.ErrorIs(t, err, errMissing)
	_, err = s.VerifyTgBotGroup(ctx, 20, id, "@example_group")
	require.ErrorIs(t, err, errMissing)
	require.Zero(t, calls)
	hook, err := s.SyncTgBotGroups(ctx, 10, id)
	require.NoError(t, err)
	require.Equal(t, "webhook", hook.Discovery)
	require.Equal(t, 1, calls)
	webhook = false
	result, err := s.SyncTgBotGroups(ctx, 10, id)
	require.NoError(t, err)
	require.Equal(t, 7, calls)
	require.Equal(t, 1, result.Verified)
	require.Equal(t, 1, result.Unconfirmed)
	require.Len(t, result.Groups, 1)
	g := result.Groups[0]
	require.Equal(t, "-1009876543210", g.ChatID)
	require.Equal(t, "administrator", g.Role)
	require.True(t, *g.Anonymous)
	require.Equal(t, map[string]bool{"can_manage_chat": true, "can_pin_messages": true, "can_restrict_members": false}, g.Permissions)
	require.Equal(t, "活动群", g.Title)
	require.Equal(t, "example_group", g.Username)
	require.Equal(t, "public", g.Visibility)
	require.True(t, g.CountCurrent)
	require.Equal(t, 26, *g.MemberCount)
	require.False(t, g.VerifiedAt.IsZero())
	data, err := json.Marshal(result)
	require.NoError(t, err)
	for _, hidden := range []string{"private content", "BotRecordID", mockToken, "webhook", "user_id"} {
		require.NotContains(t, string(data), hidden)
	}
	result, err = s.SyncTgBotGroups(ctx, 10, id)
	require.NoError(t, err)
	require.Len(t, result.Groups, 1)
	webhook = true
	before := calls
	result, err = s.SyncTgBotGroups(ctx, 10, id)
	require.NoError(t, err)
	require.Equal(t, before+4, calls)
	require.Equal(t, "webhook", result.Discovery)
	require.Equal(t, 1, result.Verified)
	require.Len(t, result.Groups, 1)
	require.ErrorIs(t, s.DeleteTgBot(ctx, 20, id), errMissing)
	groups, err := s.GetTgBotGroupList(ctx, 10, id)
	require.NoError(t, err)
	require.Len(t, groups, 1)
	require.NoError(t, s.DeleteTgBot(ctx, 10, id))
	var count int64
	require.NoError(t, s.db.Model(&model.TgBotGroup{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestMembershipChanges(t *testing.T) {
	ctx := t.Context()
	s, id := groupStore(t)
	var answer string
	rotate := false
	chatType := "group"
	s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/getChat") {
			input, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			require.Contains(t, []string{`{"chat_id":"@my_team"}`, `{"chat_id":-123}`}, string(input))
			return testTelegramReply(200, `{"ok":true,"result":{"id":-123,"type":"`+chatType+`","title":"示例群"}}`)
		}
		if strings.HasSuffix(r.URL.Path, "/getChatMemberCount") {
			return testTelegramReply(200, `{"ok":true,"result":77}`)
		}
		require.True(t, strings.HasSuffix(r.URL.Path, "/getChatMember"))
		if rotate {
			require.NoError(t, s.UpdateTgBot(ctx, 10, id, request.TgBotInfo{SealedToken: seal(t, s, mockToken+"_new")}))
		}
		if answer == "" {
			return testTelegramReply(429, `{"ok":false,"error_code":429}`)
		}
		return testTelegramReply(200, `{"ok":true,"result":{"user":{"id":123456789},`+answer+`}}`)
	})
	for _, bad := range []string{"", "123", "-0", "-9999999999999999", "https://t.me/test", mockToken} {
		_, err := s.VerifyTgBotGroup(ctx, 10, id, bad)
		require.Error(t, err)
	}
	chatType = "private"
	_, err := s.VerifyTgBotGroup(ctx, 10, id, "@my_team")
	require.ErrorIs(t, err, errChat)
	chatType = "group"
	for _, status := range []string{`"status":"left"`, `"status":"kicked"`, `"status":"restricted","is_member":false`} {
		answer = `"status":"member"`
		res, err := s.VerifyTgBotGroup(ctx, 10, id, " @my_team ")
		require.NoError(t, err)
		require.Len(t, res.Groups, 1)
		require.Equal(t, "member", res.Groups[0].Role)
		answer = `"status":"restricted","is_member":true`
		res, err = s.VerifyTgBotGroup(ctx, 10, id, "-123")
		require.NoError(t, err)
		require.Len(t, res.Groups, 1)
		require.Equal(t, "restricted", res.Groups[0].Role)
		answer = ""
		_, err = s.VerifyTgBotGroup(ctx, 10, id, "-123")
		require.ErrorIs(t, err, errGroupBusy)
		groups, err := s.GetTgBotGroupList(ctx, 10, id)
		require.NoError(t, err)
		require.Len(t, groups, 1)
		answer = status
		res, err = s.VerifyTgBotGroup(ctx, 10, id, "-123")
		require.NoError(t, err)
		require.Empty(t, res.Groups)
		require.Equal(t, 1, res.Left)
	}
	rotate = true
	answer = `"status":"member"`
	_, err = s.VerifyTgBotGroup(ctx, 10, id, "-123")
	require.ErrorIs(t, err, errMissing)
	groups, err := s.GetTgBotGroupList(ctx, 10, id)
	require.NoError(t, err)
	require.Empty(t, groups)
}

func TestGroupPermissionSources(t *testing.T) {
	chat := groupChat{Type: "supergroup", Permissions: json.RawMessage(`{"can_send_messages":true,"can_send_photos":false,"can_delete_messages":true}`)}
	raw := json.RawMessage(`{"can_send_messages":false,"can_delete_messages":true,"can_manage_topics":true,"can_manage_chat":null,"custom_title":"internal"}`)
	require.Equal(t, map[string]bool{"can_send_messages": true, "can_send_photos": false}, groupPermissions(chat, "member", raw))
	require.Equal(t, map[string]bool{"can_send_messages": false, "can_manage_topics": true}, groupPermissions(chat, "restricted", raw))
	require.Equal(t, map[string]bool{"can_delete_messages": true, "can_manage_topics": true}, groupPermissions(chat, "administrator", raw))
	require.Len(t, groupPermissions(chat, "creator", raw), len(adminRights))
	chat.Type = "group"
	require.Equal(t, map[string]bool{"can_delete_messages": true}, groupPermissions(chat, "administrator", raw))
}

func TestNewGroupThenPromotionWithoutFurtherUpdates(t *testing.T) {
	ctx := t.Context()
	s, id := groupStore(t)
	pending := true
	s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/bot" + mockToken + "/getWebhookInfo":
			if pending {
				return testTelegramReply(200, `{"ok":true,"result":{"url":"","pending_update_count":1}}`)
			}
			return testTelegramReply(200, `{"ok":true,"result":{"url":"","pending_update_count":0}}`)
		case "/bot" + mockToken + "/getUpdates":
			require.True(t, pending, "must skip getUpdates on an empty queue")
			return testTelegramReply(200, `{"ok":true,"result":[{"my_chat_member":{"chat":{"id":-333,"type":"group"}}}]}`)
		case "/bot" + mockToken + "/getChat":
			return testTelegramReply(200, `{"ok":true,"result":{"id":-333,"type":"group","title":"测试","permissions":{"can_send_messages":true}}}`)
		case "/bot" + mockToken + "/getChatMemberCount":
			return testTelegramReply(200, `{"ok":true,"result":26}`)
		case "/bot" + mockToken + "/getChatMember":
			if pending {
				return testTelegramReply(200, `{"ok":true,"result":{"status":"member","user":{"id":123456789}}}`)
			}
			return testTelegramReply(200, `{"ok":true,"result":{"status":"administrator","is_anonymous":false,"can_invite_users":true,"user":{"id":123456789}}}`)
		default:
			t.Fatal("unexpected method")
		}
		return nil, nil
	})
	result, err := s.SyncTgBotGroups(ctx, 10, id)
	require.NoError(t, err)
	require.Len(t, result.Groups, 1)
	require.Equal(t, map[string]bool{"can_send_messages": true}, result.Groups[0].Permissions)
	pending = false
	result, err = s.SyncTgBotGroups(ctx, 10, id)
	require.NoError(t, err)
	require.Len(t, result.Groups, 1)
	require.Equal(t, "administrator", result.Groups[0].Role)
	require.Equal(t, map[string]bool{"can_invite_users": true}, result.Groups[0].Permissions)
	require.False(t, *result.Groups[0].Anonymous)
}

func TestSyncLinkedChannelWithFileReceiver(t *testing.T) {
	s, id := groupStore(t)
	botID := "123456789"
	require.NoError(t, s.db.Create(&model.TgFileConfig{OwnerID: 10, BotRecordID: id, Enabled: true, ActiveBotID: &botID, Status: "running"}).Error)
	require.NoError(t, s.db.Create(&model.TgBotGroup{BotRecordID: id, ChatID: "-333", Type: "supergroup", Title: "讨论组", Role: "administrator"}).Error)
	channelRole := "left"
	var chats, members []int64
	s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		var input map[string]int64
		require.NoError(t, json.NewDecoder(r.Body).Decode(&input))
		chat := input["chat_id"]
		switch r.URL.Path {
		case "/bot" + mockToken + "/getWebhookInfo":
			return testTelegramReply(200, `{"ok":true,"result":{"url":"","pending_update_count":1}}`)
		case "/bot" + mockToken + "/getChat":
			chats = append(chats, chat)
			if chat == -333 {
				return testTelegramReply(200, `{"ok":true,"result":{"id":-333,"type":"supergroup","title":"讨论组","linked_chat_id":-444}}`)
			}
			return testTelegramReply(200, `{"ok":true,"result":{"id":-444,"type":"channel","title":"关联频道","linked_chat_id":-333}}`)
		case "/bot" + mockToken + "/getChatMember":
			members = append(members, chat)
			require.EqualValues(t, 123456789, input["user_id"])
			role := "administrator"
			if chat == -444 {
				role = channelRole
			}
			return testTelegramReply(200, `{"ok":true,"result":{"user":{"id":123456789},"status":"`+role+`"}}`)
		case "/bot" + mockToken + "/getChatMemberCount":
			return testTelegramReply(200, `{"ok":true,"result":26}`)
		default:
			t.Fatal("同步不得与文件接收器争用 getUpdates 或发起其他请求")
		}
		return nil, nil
	})
	// 第一次未加入频道，第二次找回频道，第三次双方均已缓存且相互关联。
	for _, role := range []string{"left", "administrator", "administrator"} {
		channelRole, chats, members = role, nil, nil
		result, err := s.SyncTgBotGroups(t.Context(), 10, id)
		require.NoError(t, err)
		require.ElementsMatch(t, []int64{-333, -444}, chats)
		require.ElementsMatch(t, []int64{-333, -444}, members)
		want := map[string]string{"-333": "supergroup"}
		if role == "administrator" {
			want["-444"] = "channel"
		}
		require.Len(t, result.Groups, len(want))
		for _, g := range result.Groups {
			require.Equal(t, want[g.ChatID], g.Type)
			require.Equal(t, "administrator", g.Role)
		}
	}
}

func TestReceiverRecoversMissingChannelFromPosts(t *testing.T) {
	for _, event := range []string{"channel_post", "edited_channel_post"} {
		t.Run(event, func(t *testing.T) {
			f := newPublisher(t)
			reply := f.reply
			f.reply = func(method string, p map[string]any) (int, string) {
				if method == "getChat" {
					return 400, `{"ok":false,"error_code":400}`
				}
				return reply(method, p)
			}
			batch := func(events ...string) {
				t.Helper()
				var updates []json.RawMessage
				for i, kind := range events {
					data, err := json.Marshal(map[string]any{
						"update_id": f.cfg.Offset + int64(i) + 1,
						kind:        map[string]any{"chat": groupChat{ID: -201, Type: "channel"}, "text": "/new 不应收录"},
					})
					require.NoError(t, err)
					updates = append(updates, data)
				}
				require.NoError(t, f.s.processFileBatch(t.Context(), f.bot, &f.cfg, mockToken, updates))
			}
			batch("my_chat_member")
			batch(event, event)
			require.Equal(t, []string{"getChat", "getChat"}, f.calls)
			f.reply = reply
			batch(event)
			batch(event)
			require.Equal(t, []string{"getChat", "getChat", "getChat", "getChatMember", "getChatMemberCount"}, f.calls)
			groups, err := f.s.GetTgBotGroupList(t.Context(), f.bot.OwnerID, f.bot.ID)
			require.NoError(t, err)
			require.Len(t, groups, 1)
			require.Equal(t, "-201", groups[0].ChatID)
			require.True(t, groups[0].Permissions["can_post_messages"])
		})
	}
}

func TestChannelInvitesPostsAndAdminPermissions(t *testing.T) {
	ctx := t.Context()
	events := []string{"my_chat_member", "channel_post", "edited_channel_post"}
	for _, event := range events {
		t.Run(event, func(t *testing.T) {
			s, id := groupStore(t)
			s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
				switch r.URL.Path {
				case "/bot" + mockToken + "/getWebhookInfo":
					return testTelegramReply(200, `{"ok":true,"result":{"url":"","pending_update_count":1}}`)
				case "/bot" + mockToken + "/getUpdates":
					return testTelegramReply(200, `{"ok":true,"result":[{"`+event+`":{"chat":{"type":"channel","id":-1009876543210},"text":"never persist"}}]}`)
				case "/bot" + mockToken + "/getChat":
					return testTelegramReply(200, `{"ok":true,"result":{"id":-1009876543210,"type":"channel","title":"订阅频道"}}`)
				case "/bot" + mockToken + "/getChatMemberCount":
					return testTelegramReply(200, `{"ok":true,"result":26}`)
				case "/bot" + mockToken + "/getChatMember":
					return testTelegramReply(200, `{"ok":true,"result":{"user":{"id":123456789},"status":"administrator","can_post_messages":true,"can_edit_messages":true,"can_promote_members":false,"can_manage_direct_messages":true,"can_pin_messages":true,"can_manage_topics":true}}`)
				default:
					t.Fatal("unexpected method")
				}
				return nil, nil
			})
			result, err := s.SyncTgBotGroups(ctx, 10, id)
			require.NoError(t, err)
			require.Len(t, result.Groups, 1)
			g := result.Groups[0]
			require.Equal(t, "channel", g.Type)
			require.Equal(t, "administrator", g.Role)
			require.Equal(t, map[string]bool{"can_post_messages": true, "can_edit_messages": true, "can_promote_members": false, "can_manage_direct_messages": true}, g.Permissions)
			encoded, err := json.Marshal(g)
			require.NoError(t, err)
			require.NotContains(t, string(encoded), "never persist")
			again, err := s.VerifyTgBotGroup(ctx, 10, id, "-1009876543210")
			require.NoError(t, err)
			require.Len(t, again.Groups, 1)
		})
	}
}
