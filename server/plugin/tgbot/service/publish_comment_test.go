package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func commentPublisher(t *testing.T) (*publishFixture, model.TgPublishTask) {
	t.Helper()
	f := newPublisher(t)
	target := f.target("-201", true)
	ctx, db := t.Context(), f.s.db
	tpl := request.TgPublishTemplateReq{ID: f.tpl.ID, BotRecordID: f.bot.ID, Name: "评论领取", Body: "{标题}", Mode: "comment", PhotoCount: 2, IntervalSeconds: 3, CommentKeyword: "领取"}
	require.NoError(t, f.s.SaveTgPublishTemplate(ctx, 10, tpl))
	require.NotEmpty(t, f.plan().Routes[0].Blocked)
	share, err := createDefaultShare(db, f.cfg, f.r.ID)
	require.NoError(t, err)
	route := f.plan().Routes[0]
	require.Empty(t, route.Blocked)
	require.Contains(t, route.Caption, "评论「领取」")
	require.Contains(t, route.Caption, "@demo_files_bot")
	require.NotContains(t, route.Caption, share.Code)
	require.Empty(t, route.ReplyBatches)
	require.NoError(t, prepareNewPublish(db, f.r, f.cats, true, nil))
	posted := f.step(target.ID)
	require.Equal(t, "waiting", posted.Status)
	require.Equal(t, share.ID, posted.ShareID)
	require.Equal(t, "领取", posted.CommentKeyword)
	require.NoError(t, f.s.recordPublishForward(ctx, f.bot, f.forward(-202, posted.PostID, 752)))
	f.calls = nil
	f.payloads = nil
	return f, posted
}

func (f *publishFixture) comment(id, user int64, word string) fileUpdate {
	u := f.message(id, word)
	u.Message.From.ID = user
	u.Message.Chat.ID = -202
	u.Message.ThreadID = 752
	return u
}

func (f *publishFixture) commentBatch(updates ...fileUpdate) {
	f.t.Helper()
	var batch []json.RawMessage
	for _, u := range updates {
		b, err := json.Marshal(u)
		require.NoError(f.t, err)
		batch = append(batch, b)
	}
	require.NoError(f.t, f.s.processFileBatch(f.t.Context(), f.bot, &f.cfg, mockToken, batch))
}

// 专属码的随机部分也能包含 R_。固定一条这样的记录，覆盖私信和按钮两条路径。
func (f *publishFixture) setCommentCodeWithEmbeddedPrefix() {
	f.t.Helper()
	result := f.s.db.Model(&model.TgCommentLink{}).Where("bot_record_id = ? AND comment_id = ?", f.bot.ID, 801).
		UpdateColumn("code", "C_abcdefghR_klmnopqrstuvwx")
	require.NoError(f.t, result.Error)
	require.EqualValues(f.t, 1, result.RowsAffected)
}

func TestCommentPrivateRecipient(t *testing.T) {
	f, task := commentPublisher(t)
	ctx, db := t.Context(), f.s.db
	first := f.comment(801, 900, " 领取 ")
	first.Message.ThreadID = 0
	first.Message.ReplyTo = f.forward(-202, task.PostID, 752)
	f.commentBatch(first) // 先于发布线程核对回执
	require.Equal(t, "success", f.step(task.TargetID).Status)
	require.EqualValues(t, 752, f.task(task.TargetID).ReplyID)
	require.NoError(t, db.Where("bot_record_id = ?", f.bot.ID).Delete(&model.TgPublishForward{}).Error)
	f.commentBatch(first, f.comment(802, 900, "领取"), f.comment(803, 901, "领取"))
	// 跳过 offset 去重直接重放同一条消息，不能生成第二个领取入口。
	handled, err := f.s.handlePublishComment(ctx, f.bot, first)
	require.NoError(t, err)
	require.True(t, handled)
	var links []model.TgCommentLink
	require.NoError(t, db.Order("id").Find(&links).Error)
	require.Len(t, links, 3)
	require.NotEqual(t, links[0].Code, links[1].Code)
	f.setCommentCodeWithEmbeddedPrefix()
	require.NoError(t, db.First(&links[0], links[0].ID).Error)
	require.Empty(t, f.calls)
	for range 4 {
		f.s.sendCommentLink(ctx, f.bot, f.cfg, mockToken, make(fileDeliveryPace))
	}
	require.Equal(t, []string{"sendMessage", "sendMessage", "sendMessage"}, f.calls)
	for i, link := range links {
		require.EqualValues(t, 801+i, link.CommentID)
		require.Equal(t, []string{"900", "900", "901"}[i], link.UserID)
		require.Equal(t, link.UserID, f.payloads[i]["chat_id"])
		text := f.payloads[i]["text"].(string)
		require.True(t, strings.HasPrefix(link.Code, "C_"))
		require.Equal(t, 1, strings.Count(text, "?start="))
		require.Contains(t, strings.Split(text, "\n"), shareURL(f.bot.Username, link.Code))
		require.NotContains(t, text, task.ShareURL)
		keys := f.payloads[i]["reply_markup"].(map[string]any)["inline_keyboard"].([]any)
		button := keys[0].([]any)[0].(map[string]any)
		require.Equal(t, shareURL(f.bot.Username, link.Code), button["copy_text"].(map[string]any)["text"])
	}
	lookup := "/start " + links[0].Code
	f.commentBatch(f.privateMessage(804, 901, lookup))
	require.Contains(t, f.payloads[3]["text"], errShareUnavailable.Error())
	f.commentBatch(f.privateMessage(805, 900, lookup))
	var jobs []model.TgDelivery
	require.NoError(t, db.Find(&jobs).Error)
	require.Len(t, jobs, 1)
	require.Equal(t, "900", jobs[0].UserID)
	require.Equal(t, task.ShareID, jobs[0].ShareID)
	require.Equal(t, links[0].Code, jobs[0].EntryCode)
	require.Equal(t, task.ShareURL, shareURL(f.bot.Username, jobs[0].LinkCode))
}

func TestCommentRejectUnrelatedMessages(t *testing.T) {
	f, task := commentPublisher(t)
	require.Equal(t, "success", f.step(task.TargetID).Status)
	ctx := t.Context()
	for _, change := range []func(*fileMessage){
		func(m *fileMessage) { m.Chat.ID = -203 }, func(m *fileMessage) { m.ThreadID = 0 }, func(m *fileMessage) { m.ThreadID = 750 },
		func(m *fileMessage) { m.Text = "想要领取" }, func(m *fileMessage) { m.From.IsBot = true }, func(m *fileMessage) { m.SenderChat = &groupChat{ID: -201} },
		func(m *fileMessage) { m.ForwardOrigin = f.forward(-202, task.PostID, 752).ForwardOrigin }, func(m *fileMessage) { m.ForwardDate = 10 },
		func(m *fileMessage) { m.ReplyTo = f.forward(-202, task.PostID+1, 752) }, func(m *fileMessage) { m.ReplyTo = f.forward(-202, task.PostID, 753) },
	} {
		u := f.comment(810, 900, "领取")
		change(u.Message)
		handled, err := f.s.handlePublishComment(ctx, f.bot, u)
		require.NoError(t, err)
		require.False(t, handled)
	}
	otherOwner, otherBot := f.bot, f.bot
	otherOwner.OwnerID++
	otherBot.ID++
	for _, bot := range []model.TgBot{otherOwner, otherBot} {
		handled, err := f.s.handlePublishComment(ctx, bot, f.comment(820, 900, "领取"))
		require.NoError(t, err)
		require.False(t, handled)
	}
	require.Empty(t, f.calls)
}

func TestCommentFirstStartAndRateLimit(t *testing.T) {
	f, task := commentPublisher(t)
	ctx, db := t.Context(), f.s.db
	require.Equal(t, "success", f.step(task.TargetID).Status)
	f.send = func(method string, p map[string]any) (int, string) {
		require.Equal(t, "sendMessage", method)
		require.Equal(t, "900", p["chat_id"])
		switch len(f.calls) {
		case 1:
			return 403, `{"ok":false,"error_code":403}`
		case 2:
			return 429, `{"ok":false,"error_code":429,"parameters":{"retry_after":7}}`
		}
		return 200, `{"ok":true,"result":{"message_id":90}}`
	}
	f.commentBatch(f.comment(801, 900, "领取"))
	send := func() time.Duration { return f.s.sendCommentLink(ctx, f.bot, f.cfg, mockToken, make(fileDeliveryPace)) }
	send()
	send()
	require.Len(t, f.calls, 1)
	resumed, err := resumeCommentLinks(db, f.bot, "901")
	require.NoError(t, err)
	require.False(t, resumed)
	f.commentBatch(f.privateMessage(802, 900, "/start"))
	require.Equal(t, 7*time.Second, send())
	send()
	require.Len(t, f.calls, 2)
	var link model.TgCommentLink
	require.NoError(t, db.First(&link).Error)
	require.True(t, link.NextAt.After(time.Now()))
	require.NoError(t, db.Model(&link).UpdateColumn("next_at", time.Now().UTC()).Error)
	send()
	require.Len(t, f.calls, 3)
	require.True(t, strings.HasSuffix(f.payloads[2]["text"].(string), link.Code))
	resumed, err = resumeCommentLinks(db, f.bot, "900")
	require.NoError(t, err)
	require.False(t, resumed)
	require.NoError(t, db.Model(&link).UpdateColumn("created_at", time.Now().Add(-25*time.Hour)).Error)
	_, err = accessCommentLink(db, f.bot, "900", link.Code)
	require.ErrorIs(t, err, errShareUnavailable)
	f.commentBatch(f.comment(803, 900, "领取"))
	send()
	require.Len(t, f.calls, 4)
	require.NotContains(t, f.payloads[3]["text"], link.Code)
}

func TestCommentDirectAndPreview(t *testing.T) {
	f := newPublisher(t)
	ctx, db := t.Context(), f.s.db
	channel := f.target("-201", false)
	f.target("-300", false)
	share, err := createDefaultShare(db, f.cfg, f.r.ID)
	require.NoError(t, err)
	content := f.plan().Content
	content.Direct = true
	content.CommentKeyword = "123"
	content.TargetIDs = []uint{channel.ID}
	content.Caption = "本周资料"
	preview := func() request.TgPublishSaveReq {
		plan, e := f.s.PreviewTgPublish(ctx, 10, request.TgPublishPreviewReq{ResourceID: f.r.ID, Content: &content})
		require.NoError(t, e)
		require.Len(t, plan.Routes, 2)
		require.NotEmpty(t, plan.Routes[1].Blocked)
		require.Empty(t, plan.Routes[0].VideoIDs)
		require.Empty(t, plan.Routes[0].ReplyPhotoIDs)
		require.Contains(t, plan.Routes[0].Caption, "评论「123」")
		return request.TgPublishSaveReq{ResourceID: f.r.ID, Content: &plan.Content, Version: plan.Version}
	}
	require.NoError(t, f.s.SaveTgPublishSelection(ctx, 10, preview()))
	require.Equal(t, "123", f.plan().Content.CommentKeyword)
	before := preview()
	require.NoError(t, db.Model(&share).Update("code", randomFileCode()).Error)
	require.ErrorIs(t, f.s.SubmitTgPublish(ctx, 10, request.TgPublishSubmitReq{TgPublishSaveReq: before, TargetIDs: content.TargetIDs}), errPublishChanged)
	content.Caption = shareURL(f.bot.Username, share.Code)
	require.Empty(t, preview().Content.TargetIDs)
	content.Caption = "主帖"
	require.NoError(t, f.s.SubmitTgPublish(ctx, 10, request.TgPublishSubmitReq{TgPublishSaveReq: preview(), TargetIDs: content.TargetIDs}))
	require.Equal(t, "comment", f.task(channel.ID).Mode)
	require.NotZero(t, f.task(channel.ID).ShareID)
	for _, word := range []string{"", "/start", "两 行", strings.Repeat("1", 33)} {
		tpl := request.TgPublishTemplateReq{BotRecordID: f.bot.ID, Name: "私发", Body: "{标题}", Mode: "comment", PhotoCount: 2, IntervalSeconds: 3, CommentKeyword: word}
		require.Error(t, f.s.SaveTgPublishTemplate(ctx, 10, tpl))
	}
}

func TestCommentEarlyAndPaused(t *testing.T) {
	f, task := commentPublisher(t)
	ctx, db := t.Context(), f.s.db
	require.NoError(t, db.Model(&task).UpdateColumns(map[string]any{"status": "sending", "pending_receipt": true, "post_id": 0}).Error)
	require.NoError(t, f.s.recordPublishForward(ctx, f.bot, f.forward(-202, 999, 765)))
	other := f.comment(801, 901, "领取")
	other.Message.ThreadID = 765
	f.commentBatch(f.comment(800, 900, "领取"), other)
	send := func() { f.s.sendCommentLink(ctx, f.bot, f.cfg, mockToken, make(fileDeliveryPace)) }
	send()
	require.Empty(t, f.calls)
	require.NoError(t, db.Model(&task).UpdateColumns(map[string]any{"status": "waiting", "pending_receipt": false, "post_id": 501}).Error)
	require.NoError(t, db.Model(&model.TgCommentLink{}).Where("task_id = ?", task.ID).UpdateColumn("next_at", time.Now()).Error)
	send()
	send()
	require.Len(t, f.calls, 1)
	require.Equal(t, "900", f.payloads[0]["chat_id"])
	f.commentBatch(f.comment(802, 902, "领取"))
	require.NoError(t, db.Model(&model.TgShare{}).Where("id = ?", task.ShareID).Update("enabled", false).Error)
	send()
	require.Len(t, f.calls, 1)
	var link model.TgCommentLink
	require.NoError(t, db.Where("user_id = ?", "900").Take(&link).Error)
	_, err := accessCommentLink(db, f.bot, "900", link.Code)
	require.ErrorIs(t, err, errShareUnavailable)
}

func TestCommentSameKeywordDifferentPosts(t *testing.T) {
	f, first := commentPublisher(t)
	ctx, db := t.Context(), f.s.db
	require.Equal(t, "success", f.step(first.TargetID).Status)
	other := f.r
	other.ID, other.Title = 0, "第二个合集"
	require.NoError(t, db.Create(&other).Error)
	share, err := createDefaultShare(db, f.cfg, other.ID)
	require.NoError(t, err)
	second := f.task(first.TargetID)
	second.ID, second.DedupeKey, second.PostID, second.ReplyID = 0, nil, 509, 770
	second.ResourceID, second.ShareID, second.ShareURL = other.ID, share.ID, shareURL(f.bot.Username, share.Code)
	require.NoError(t, db.Create(&second).Error)
	another := f.comment(802, 900, "领取")
	another.Message.ThreadID = 770
	f.commentBatch(f.comment(801, 900, "领取"), another)
	for _, id := range []uint{first.ResourceID, other.ID} {
		f.s.sendCommentLink(ctx, f.bot, f.cfg, mockToken, make(fileDeliveryPace))
		_, entry, ok := strings.Cut(f.payloads[len(f.payloads)-1]["text"].(string), "?start=")
		require.True(t, ok)
		access, err := accessCommentLink(db, f.bot, "900", entry)
		require.NoError(t, err)
		require.Equal(t, id, access.Resource.ID)
	}
}

func TestCommentRecipientButtons(t *testing.T) {
	for _, mode := range []string{"catalog", "page"} {
		t.Run(mode, func(t *testing.T) {
			f, task := commentPublisher(t)
			ctx, db := t.Context(), f.s.db
			require.Equal(t, "success", f.step(task.TargetID).Status)
			require.NoError(t, db.Model(&model.TgShare{}).Where("id = ?", task.ShareID).Update("mode", mode).Error)
			f.commentBatch(f.comment(801, 900, "领取"))
			f.setCommentCodeWithEmbeddedPrefix()
			f.s.sendCommentLink(ctx, f.bot, f.cfg, mockToken, make(fileDeliveryPace))
			var link model.TgCommentLink
			require.NoError(t, db.First(&link).Error)
			f.start(802, 900, link.Code)
			var notice int64 = 1002
			if mode == "page" {
				job := f.job()
				a, err := accessCommentLink(db, f.bot, job.UserID, link.Code)
				require.NoError(t, err)
				require.NoError(t, f.s.pauseFilePage(ctx, mockToken, a, &job))
				notice = f.job().NoticeID
			}
			keys := f.payloads[len(f.calls)-1]["reply_markup"].(map[string]any)["inline_keyboard"].([]any)
			action := keys[0].([]any)[0].(map[string]any)["callback_data"].(string)
			parts := strings.Split(action, ":")
			require.Len(t, parts, 4)
			require.Equal(t, "out", parts[0])
			require.Equal(t, map[string]string{"catalog": "pick", "page": "next"}[mode], parts[1])
			require.Equal(t, link.Code, parts[2])
			f.callback(803, 901, notice, action)
			require.Equal(t, errShareUnavailable.Error(), f.payloads[len(f.calls)-1]["text"])
			f.callback(804, 900, notice, action)
			job := f.job()
			require.Equal(t, "900", job.UserID)
			require.Equal(t, link.Code, job.EntryCode)
			require.Equal(t, "queued", job.Status)
			require.False(t, job.Waiting)
			require.Equal(t, task.ShareURL, shareURL(f.bot.Username, job.LinkCode))
		})
	}
}

func TestCommentNoticeRepliesAndDeletesOnlyBotMessages(t *testing.T) {
	f, task := commentPublisher(t)
	ctx, db := t.Context(), f.s.db
	require.Equal(t, "success", f.step(task.TargetID).Status)
	f.commentBatch(f.comment(801, 900, "领取"), f.comment(802, 900, "领取"), f.comment(803, 901, "领取"))
	pace := make(fileDeliveryPace)
	for range 2 {
		f.s.sendCommentLink(ctx, f.bot, f.cfg, mockToken, pace)
	}
	require.Equal(t, "900", f.payloads[0]["chat_id"])
	require.Equal(t, "901", f.payloads[1]["chat_id"])
	f.s.sendCommentLink(ctx, f.bot, f.cfg, mockToken, make(fileDeliveryPace))
	require.Equal(t, "900", f.payloads[2]["chat_id"])
	f.send = func(method string, p map[string]any) (int, string) {
		require.Equal(t, "-202", p["chat_id"])
		if method == "deleteMessage" {
			require.Greater(t, p["message_id"].(float64), float64(1000))
			return 200, `{"ok":true,"result":true}`
		}
		require.Equal(t, "sendMessage", method)
		require.Contains(t, p["text"], "已私发")
		require.NotContains(t, fmt.Sprint(p), "?start=")
		require.NotContains(t, fmt.Sprint(p), "C_")
		return 200, fmt.Sprintf(`{"ok":true,"result":{"message_id":%d,"chat":{"id":-202},"from":{"id":%s,"is_bot":true}}}`, 1000+len(f.calls), f.bot.BotID)
	}
	notice := func() { f.s.processCommentNotice(ctx, f.bot, f.cfg, mockToken) }
	sent := time.Now().UTC()
	for i, id := range []int{801, 803, 802} {
		notice()
		require.Equal(t, map[string]any{"message_id": float64(id), "allow_sending_without_reply": false}, f.payloads[3+i]["reply_parameters"])
	}
	notice()
	require.Len(t, f.calls, 6)
	var scheduled []model.TgCommentLink
	require.NoError(t, db.Where("notice_state = ?", "delete").Order("notice_id").Find(&scheduled).Error)
	require.Len(t, scheduled, 3)
	for i, item := range scheduled {
		require.EqualValues(t, 1004+i, item.NoticeID)
		require.NotNil(t, item.NoticeAt)
		require.False(t, item.NoticeAt.Before(sent.Add(5*time.Second)))
		require.False(t, item.NoticeAt.After(time.Now().Add(5*time.Second)))
	}
	require.NoError(t, db.Model(&model.TgCommentLink{}).Where("notice_state = ?", "delete").UpdateColumn("notice_at", time.Now().UTC().Add(-time.Second)).Error)
	for range 4 {
		notice()
	}
	require.Equal(t, []string{"deleteMessage", "deleteMessage", "deleteMessage"}, f.calls[6:])
	var deleted []float64
	for _, p := range f.payloads[6:] {
		deleted = append(deleted, p["message_id"].(float64))
	}
	require.ElementsMatch(t, []float64{1004, 1005, 1006}, deleted)
}

func TestCommentNoticeFirstStartAndRetry(t *testing.T) {
	f, task := commentPublisher(t)
	ctx, db := t.Context(), f.s.db
	require.Equal(t, "success", f.step(task.TargetID).Status)
	f.commentBatch(f.comment(801, 900, "领取"))
	f.send = func(method string, p map[string]any) (int, string) {
		switch len(f.calls) {
		case 1:
			return 403, `{"ok":false,"error_code":403}`
		case 2, 5:
			return 429, `{"ok":false,"error_code":429,"parameters":{"retry_after":8}}`
		case 3:
			require.Equal(t, "-202", p["chat_id"])
			require.Contains(t, p["text"], "/start")
			require.NotContains(t, p["text"], "已私发")
			return 200, fmt.Sprintf(`{"ok":true,"result":{"message_id":955,"chat":{"id":-202},"from":{"id":%s,"is_bot":true}}}`, f.bot.BotID)
		case 4:
			require.Equal(t, "900", p["chat_id"])
			return 200, `{"ok":true,"result":{"message_id":91}}`
		case 6:
			require.Equal(t, "deleteMessage", method)
			require.EqualValues(t, 955, p["message_id"])
			return 200, `{"ok":true,"result":true}`
		}
		t.Fatalf("unexpected additional call %s", method)
		return 0, ""
	}
	send := func() { f.s.sendCommentLink(ctx, f.bot, f.cfg, mockToken, make(fileDeliveryPace)) }
	notice := func() { f.s.processCommentNotice(ctx, f.bot, f.cfg, mockToken) }
	due := func() {
		require.NoError(t, db.Model(&model.TgCommentLink{}).Where("comment_id = ?", 801).UpdateColumn("notice_at", time.Now().UTC().Add(-time.Second)).Error)
	}
	send()
	notice()
	notice()
	require.Len(t, f.calls, 2)
	due()
	notice()
	f.commentBatch(f.privateMessage(802, 900, "/start"))
	send()
	due()
	notice()
	notice()
	require.Len(t, f.calls, 5)
	due()
	notice()
	notice()
	require.Len(t, f.calls, 6)
}

func TestCommentCopyCaption(t *testing.T) {
	f := newPublisher(t)
	task := model.TgPublishTask{Mode: "comment", CommentKeyword: "领取", Caption: "📦 示例「领取」\n在本帖下评论「领取」"}
	for _, count := range []int{1, 2} {
		msg, err := f.s.preparePublishMessage(t.Context(), mockToken, task, f.items[:count])
		require.NoError(t, err)
		params := msg.params
		if count == 2 {
			media := params["media"].([]map[string]any)
			require.NotContains(t, media[1], "caption_entities")
			params = media[0]
		}
		entity := params["caption_entities"].([]map[string]any)[0]
		require.Equal(t, "code", entity["type"])
		offset := entity["offset"].(int)
		caption := utf16.Encode([]rune(task.Caption))
		require.Equal(t, "领取", string(utf16.Decode(caption[offset:offset+entity["length"].(int)])))
		require.Equal(t, len(caption)-3, offset)
		msg.close()
	}
}

func TestCommentNoticeMissingParentOrWrongReceipt(t *testing.T) {
	f, task := commentPublisher(t)
	ctx, db := t.Context(), f.s.db
	require.Equal(t, "success", f.step(task.TargetID).Status)
	for i := range 4 {
		f.commentBatch(f.comment(int64(801+i), int64(900+i), "领取"))
		f.s.sendCommentLink(ctx, f.bot, f.cfg, mockToken, make(fileDeliveryPace))
	}
	f.send = func(method string, p map[string]any) (int, string) {
		require.Equal(t, "sendMessage", method)
		require.Equal(t, "-202", p["chat_id"])
		reply := p["reply_parameters"].(map[string]any)
		require.Equal(t, false, reply["allow_sending_without_reply"])
		switch int(reply["message_id"].(float64)) {
		case 801: // 原评论已删
			return 400, `{"ok":false,"error_code":400}`
		case 802: // 其他 Bot 的消息
			return 200, `{"ok":true,"result":{"message_id":931,"chat":{"id":-202},"from":{"id":9988,"is_bot":true}}}`
		case 803: // 其他群的消息
			return 200, fmt.Sprintf(`{"ok":true,"result":{"message_id":932,"chat":{"id":-203},"from":{"id":%s,"is_bot":true}}}`, f.bot.BotID)
		case 804: // 不能用用户的评论编号删除
			return 200, fmt.Sprintf(`{"ok":true,"result":{"message_id":804,"chat":{"id":-202},"from":{"id":%s,"is_bot":true}}}`, f.bot.BotID)
		}
		t.Fatalf("unexpected reply to %v", reply)
		return 0, ""
	}
	for range 5 {
		f.s.processCommentNotice(ctx, f.bot, f.cfg, mockToken)
	}
	require.Len(t, f.calls, 8)
	var pending int64
	require.NoError(t, db.Model(&model.TgCommentLink{}).Where("notice_state <> 'done' OR notice_at IS NOT NULL OR notice_id > 0").Count(&pending).Error)
	require.Zero(t, pending)
}
