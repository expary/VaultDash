package service

import (
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func (f *publishFixture) sendLink() {
	f.t.Helper()
	f.s.sendCommentLink(f.t.Context(), f.bot, f.cfg, mockToken, make(fileDeliveryPace))
}

func TestCommentUnconfirmedPrivateMessageAndLateNoticeCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, task := commentPublisher(t)
		ctx, db := t.Context(), f.s.db
		require.Equal(t, "success", f.step(task.TargetID).Status)
		f.commentBatch(f.comment(801, 900, "领取"))
		var link model.TgCommentLink
		require.NoError(t, db.First(&link).Error)
		privateAttempts := 0
		f.send = func(method string, p map[string]any) (int, string) {
			if method == "deleteMessage" {
				require.Equal(t, "-202", p["chat_id"])
				require.EqualValues(t, 999, p["message_id"])
				return 200, `{"ok":true,"result":true}`
			}
			require.Equal(t, "sendMessage", method)
			if p["chat_id"] == "900" {
				privateAttempts++
				require.Contains(t, p["text"], link.Code)
				if privateAttempts == 1 {
					return 500, `{"ok":false,"error_code":500}`
				}
				return 200, `{"ok":true,"result":{"message_id":93,"chat":{"id":900}}}`
			}
			require.Equal(t, "-202", p["chat_id"])
			require.Equal(t, map[string]any{"message_id": float64(801), "allow_sending_without_reply": false}, p["reply_parameters"])
			require.Contains(t, p["text"], "/start")
			require.NotContains(t, p["text"], "已私发")
			require.NotContains(t, fmt.Sprint(p), link.Code)
			require.NotContains(t, fmt.Sprint(p), "?start=")
			return 200, fmt.Sprintf(`{"ok":true,"result":{"message_id":999,"chat":{"id":-202},"from":{"is_bot":true,"id":%s}}}`, f.bot.BotID)
		}
		notice := func() { f.s.processCommentNotice(ctx, f.bot, f.cfg, mockToken) }
		f.sendLink()
		f.sendLink()
		notice()
		require.Equal(t, 1, privateAttempts)
		require.NoError(t, db.First(&link, link.ID).Error)
		require.Equal(t, "waiting", link.Status)
		require.Equal(t, "delete", link.NoticeState)
		resumed, err := resumeCommentLinks(db, f.bot, "901")
		require.NoError(t, err)
		require.False(t, resumed)
		f.commentBatch(f.privateMessage(802, 900, "/start"))
		f.sendLink()
		notice()
		require.Equal(t, 2, privateAttempts)
		require.NoError(t, db.First(&link, link.ID).Error)
		require.Equal(t, "sent", link.Status)
		require.Equal(t, []string{"sendMessage", "sendMessage", "sendMessage"}, f.calls)

		// 先清扫过期入口，再恢复接收器。撤回任务仍有效，旧链接不能再领取。
		time.Sleep(25 * time.Hour)
		cleanupCommentLinks(db, time.Now().UTC())
		_, err = accessCommentLink(db, f.bot, "900", link.Code)
		require.ErrorIs(t, err, errShareUnavailable)
		require.NoError(t, db.Model(&f.cfg).UpdateColumn("lease_until", time.Now().Add(time.Hour)).Error)
		notice()
		notice()
		require.Equal(t, []string{"deleteMessage"}, f.calls[3:])
		cleanupCommentLinks(db, time.Now().UTC())
		var count int64
		require.NoError(t, db.Model(&model.TgCommentLink{}).Where("id = ?", link.ID).Count(&count).Error)
		require.Zero(t, count)
	})
}

func TestCommentResumeLastClaimFromSamePostOnly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, task := commentPublisher(t)
		db := f.s.db
		task = f.step(task.TargetID)
		require.Equal(t, "success", task.Status)
		second := task
		second.ID, second.DedupeKey, second.PostID, second.ReplyID = 0, nil, 502, 770
		require.NoError(t, db.Create(&second).Error)
		require.NoError(t, db.Model(&model.TgShare{}).Where("id = ?", task.ShareID).UpdateColumns(map[string]any{"mode": "page", "max_claims": 1}).Error)
		require.NoError(t, db.Model(&f.cfg).UpdateColumn("lease_until", time.Now().Add(36*time.Hour)).Error)
		require.NoError(t, db.Model(&f.r).UpdateColumn("file_count", 11).Error)
		for i := 5; i <= 11; i++ {
			item := f.items[0]
			item.ID, item.Position, item.SourceMessageID, item.FileID = 0, i, int64(i), fmt.Sprintf("file-%d", i)
			require.NoError(t, db.Create(&item).Error)
		}
		f.commentBatch(f.comment(801, 900, "领取"))
		f.sendLink()
		var first model.TgCommentLink
		require.NoError(t, db.First(&first).Error)
		time.Sleep(commentLifetime - time.Minute)
		f.send = func(method string, p map[string]any) (int, string) {
			if method == "sendPhoto" || method == "sendVideo" {
				return 200, `{"ok":true,"result":{"message_id":123,"chat":{"id":900}}}`
			}
			return 0, ""
		}
		f.start(802, 900, first.Code)
		for range 10 {
			f.tick()
		}
		job := f.job()
		require.True(t, job.Waiting && job.Reserved)
		require.Equal(t, 10, job.SentCount)
		require.Equal(t, task.ID, job.CommentTaskID)
		time.Sleep(time.Minute)
		_, err := accessCommentLink(db, f.bot, "900", first.Code)
		require.ErrorIs(t, err, errShareUnavailable)
		f.callback(803, 900, job.NoticeID, fmt.Sprintf("out:next:%s:%d", first.Code, job.ID))
		require.True(t, f.job().Waiting)
		require.NoError(t, db.Delete(&first).Error)
		other := f.comment(805, 900, "领取")
		other.Message.ThreadID = 770
		f.commentBatch(f.comment(804, 901, "领取"), other, f.comment(806, 900, "领取"))
		for range 3 {
			f.sendLink()
		}
		var links []model.TgCommentLink
		require.NoError(t, db.Order("comment_id").Find(&links).Error)
		require.Len(t, links, 3)
		require.Equal(t, "closed", links[0].Status)
		require.Equal(t, "closed", links[1].Status)
		require.Equal(t, "sent", links[2].Status)
		f.start(807, 901, links[2].Code)
		f.start(808, 900, links[1].Code)
		require.True(t, f.job().Waiting)
		f.start(809, 900, links[2].Code)
		require.Equal(t, job.ID, f.job().ID)
		require.Equal(t, links[2].Code, f.job().EntryCode)
		var share model.TgShare
		require.NoError(t, db.First(&share, task.ShareID).Error)
		require.Equal(t, 1, share.Reserved)
		require.Zero(t, share.Claims)
		f.calls, f.payloads = nil, nil
		f.tick()
		require.Equal(t, "sendPhoto", f.calls[0])
		require.Equal(t, "file-11", f.payloads[0]["photo"])
		require.Equal(t, "success", f.job().Status)
		require.Equal(t, 11, f.job().SentCount)
		f.start(810, 900, links[2].Code)
		require.NoError(t, db.First(&share, task.ShareID).Error)
		require.Equal(t, 1, share.Claims)
		require.Zero(t, share.Reserved)
		var count int64
		require.NoError(t, db.Model(&model.TgDelivery{}).Count(&count).Error)
		require.EqualValues(t, 1, count)
	})
}

func TestCommentUncertainPostMatchingAndLifetime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, task := commentPublisher(t)
		db := f.s.db
		require.NoError(t, db.Model(&task).UpdateColumns(map[string]any{"status": "uncertain", "pending_receipt": true, "post_id": 0}).Error)
		require.NoError(t, f.s.recordPublishForward(t.Context(), f.bot, f.forward(-202, 999, 765)))
		other := f.comment(801, 901, "领取")
		other.Message.ThreadID = 765
		invalid := f.comment(802, 902, "领取")
		invalid.Message.Date = 0
		expired := f.comment(803, 903, "领取")
		expired.Message.Date = time.Now().Add(-commentLifetime).Unix()
		first := f.comment(804, 904, "领取")
		first.Message.Date = time.Now().Add(-8 * time.Hour).Unix()
		f.commentBatch(other, invalid, expired, first)
		f.sendLink()
		require.Empty(t, f.calls)
		var links []model.TgCommentLink
		require.NoError(t, db.Order("id").Find(&links).Error)
		require.Len(t, links, 2)
		require.Equal(t, first.Message.Date, links[1].CreatedAt.Unix())
		require.NoError(t, f.s.UpdateTgPublishTask(t.Context(), 10, request.TgPublishAction{ID: task.ID, Version: task.Version, Action: "confirm", MessageID: 501}))
		require.Equal(t, "success", f.step(task.TargetID).Status)
		_, err := f.s.handlePublishComment(t.Context(), f.bot, first)
		require.NoError(t, err)
		for range 3 {
			f.sendLink()
		}
		require.Equal(t, []string{"sendMessage"}, f.calls)
		require.Equal(t, "904", f.payloads[0]["chat_id"])
		time.Sleep(16 * time.Hour)
		_, err = accessCommentLink(db, f.bot, "904", links[1].Code)
		require.ErrorIs(t, err, errShareUnavailable)
	})
}
