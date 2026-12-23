package service

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const commentLifetime = 24 * time.Hour

var commentSharePattern = regexp.MustCompile(`(?i)(?:R|C)_[a-z0-9_-]{24}`)

// 只接受真实用户在已记录的讨论组根消息下发出的新文字。子回复用 Telegram 的线程编号。
func (s *TgBotService) handlePublishComment(ctx context.Context, bot model.TgBot, u fileUpdate) (bool, error) {
	m, user, chat := u.origin()
	if m == nil || u.Callback != nil || m.Chat.Type != "supergroup" || m.Chat.ID >= 0 || m.AutomaticForward || m.ForwardOrigin != nil || m.ForwardDate != 0 {
		return false, nil
	}
	word := strings.TrimSpace(m.Text)
	if !publishCategoryPattern.MatchString(word) {
		return false, nil
	}
	root := m.ThreadID
	if r := m.ReplyTo; r != nil {
		if r.Chat.ID != m.Chat.ID || r.ID <= 0 || r.ID >= m.ID {
			return false, nil
		}
		if root == 0 {
			root = r.ID
		}
		if r.AutomaticForward && r.ID != root {
			return false, nil
		}
	}
	if root <= 0 || root >= m.ID {
		return false, nil
	}
	db := s.db.WithContext(ctx)
	var task model.TgPublishTask
	scope := func() *gorm.DB {
		return publishScope(db, bot.OwnerID, bot.ID).Select("id, chat_id, post_id, reply_id, comment_keyword").Where("mode = ? AND discussion_id = ? AND comment_keyword = ?", "comment", chat, word)
	}
	if err := scope().Where("reply_id = ? AND status = ?", root, "success").Limit(1).Find(&task).Error; err != nil {
		return true, errStorage
	}
	postID := task.PostID
	if task.ID == 0 {
		// 评论可能比发布线程下一次检查转发回执更早到达。
		var f model.TgPublishForward
		if err := publishScope(db, bot.OwnerID, bot.ID).Where("discussion_id = ? AND reply_id = ?", chat, root).Limit(1).Find(&f).Error; err != nil {
			return true, errStorage
		}
		if f.ID == 0 {
			return false, nil
		}
		// 极早的评论和转发可能都先于发送响应。先保存转发里的频道帖子编号，发送前必须与最终回执一致。
		postID = f.PostID
		if err := scope().Where("chat_id = ?", f.ChannelID).
			Where("(post_id = ? AND status IN ?) OR (post_id = 0 AND pending_receipt = ? AND status IN ?)", postID, []string{"waiting", "queued", "sending", "success"}, true, []string{"sending", "uncertain"}).
			Order("post_id DESC").Limit(1).Find(&task).Error; err != nil {
			return true, errStorage
		}
	}
	if task.ID == 0 || postID <= 0 || task.ReplyID != 0 && task.ReplyID != root || task.CommentKeyword != word {
		return false, nil
	}
	if r := m.ReplyTo; r != nil && r.ID == root && r.ForwardOrigin != nil {
		o := r.ForwardOrigin
		if !r.AutomaticForward || o.Type != "channel" || o.MessageID != postID || strconv.FormatInt(o.Chat.ID, 10) != task.ChatID {
			return false, nil
		}
	}
	now := time.Now().UTC()
	// 积压消息沿用评论时间，未来的时间戳最多按当前时间计。
	commented := time.Unix(min(m.Date, now.Unix()), 0).UTC()
	if m.Date <= 0 || !commented.After(now.Add(-commentLifetime)) {
		return true, nil
	}
	// 同一条消息可能因 offset 提交失败而重放。用户再次评论会有新的消息编号。
	link := model.TgCommentLink{
		OwnerID: bot.OwnerID, BotRecordID: bot.ID, TaskID: task.ID, PostID: postID, UserID: user,
		DiscussionID: chat, RootID: root, CommentID: m.ID, Code: "C_" + randomFileCode()[2:],
		Status: "queued", CreatedAt: commented, NextAt: now,
	}
	return true, fileResult(db.Clauses(clause.OnConflict{DoNothing: true}).Create(&link).Error)
}

// 发送和点击时均校验任务、目标、订阅、资源及冻结的分享，不能借新分享复活旧帖子。
func commentAccess(db *gorm.DB, bot model.TgBot, link model.TgCommentLink) (fileAccess, error) {
	var a fileAccess
	scope := func() *gorm.DB { return publishScope(db, bot.OwnerID, bot.ID) }
	var task model.TgPublishTask
	if err := scope().Where("id = ? AND mode = ? AND status IN ?", link.TaskID, "comment", []string{"success", "waiting", "sending", "queued", "uncertain"}).Limit(1).Find(&task).Error; err != nil {
		return a, errStorage
	}
	if task.Status == "uncertain" || task.PostID == 0 && task.PendingReceipt && task.Status == "sending" {
		return a, errPublishStarting
	}
	if task.ID == 0 || task.PostID != link.PostID || task.ShareID == 0 || task.DiscussionID == "" || link.DiscussionID != "" && task.DiscussionID != link.DiscussionID {
		return a, errShareUnavailable
	}
	if link.RootID != 0 && task.ReplyID != link.RootID {
		if task.ReplyID != 0 || task.Status == "success" {
			return a, errShareUnavailable
		}
		// 已确认主帖但发布线程还没写入根消息，只接受对应频道、讨论组和帖子共同核验过的转发。
		var matched int64
		if scope().Model(&model.TgPublishForward{}).Where("channel_id = ? AND discussion_id = ? AND post_id = ? AND reply_id = ?", task.ChatID, task.DiscussionID, task.PostID, link.RootID).Count(&matched).Error != nil {
			return a, errStorage
		}
		if matched != 1 {
			return a, errShareUnavailable
		}
	}
	var n int64
	if scope().Model(&model.TgPublishTarget{}).Where("id = ? AND chat_id = ? AND discussion_id = ? AND enabled = ?", task.TargetID, task.ChatID, task.DiscussionID, true).Count(&n).Error != nil {
		return a, errStorage
	}
	if n == 0 {
		return a, errShareUnavailable
	}
	if task.RuleID != 0 {
		if scope().Model(&model.TgPublishRule{}).Where("id = ? AND target_id = ? AND enabled = ?", task.RuleID, task.TargetID, true).Count(&n).Error != nil {
			return a, errStorage
		}
		if n == 0 {
			return a, errShareUnavailable
		}
	}
	_, code, _ := strings.Cut(task.ShareURL, "?start=")
	if task.ShareURL != shareURL(bot.Username, code) {
		return a, errShareUnavailable
	}
	a, err := accessFileShare(db, bot, code)
	a.CommentTaskID = task.ID
	if err == nil && (a.Share.ID != task.ShareID || a.Resource.ID != task.ResourceID) {
		err = errShareUnavailable
	}
	return a, err
}

func accessCommentLink(db *gorm.DB, bot model.TgBot, user, code string) (fileAccess, error) {
	var link model.TgCommentLink
	if len(code) != 26 {
		return fileAccess{}, errShareUnavailable
	}
	if err := publishScope(db, bot.OwnerID, bot.ID).Where("user_id = ? AND code = ? AND created_at > ? AND status IN ?", user, code, time.Now().UTC().Add(-commentLifetime), []string{"sent", "waiting", "queued"}).Limit(1).Find(&link).Error; err != nil {
		return fileAccess{}, errStorage
	}
	if link.ID == 0 || link.Code != code {
		return fileAccess{}, errShareUnavailable
	}
	return commentAccess(db, bot, link)
}

// 只有本人私聊 /start 才能唤醒自己的待发入口。
func resumeCommentLinks(db *gorm.DB, bot model.TgBot, user string) (bool, error) {
	now := time.Now().UTC()
	q := publishScope(db.Model(&model.TgCommentLink{}), bot.OwnerID, bot.ID).Where("user_id = ? AND status = ? AND created_at > ?", user, "waiting", now.Add(-commentLifetime)).UpdateColumns(map[string]any{"status": "queued", "next_at": now})
	return q.RowsAffected > 0, fileResult(q.Error)
}

// 一个接收器串行处理私信。Telegram 限流期间本 Bot 等待，收件和其他 Bot 均不受影响。
func (s *TgBotService) runCommentLinks(ctx context.Context, bot model.TgBot, cfg model.TgFileConfig, token string) {
	pace := make(fileDeliveryPace)
	delay := time.Second
	for waitFile(ctx, delay) {
		delay = s.sendCommentLink(ctx, bot, cfg, token, pace)
	}
}

func (s *TgBotService) sendCommentLink(ctx context.Context, bot model.TgBot, cfg model.TgFileConfig, token string, pace fileDeliveryPace) time.Duration {
	db := s.db.WithContext(ctx)
	now := time.Now().UTC()
	var link model.TgCommentLink
	// 未核对主帖期间保留评论，让其他帖子正常投递。
	unconfirmed := publishScope(db.Model(&model.TgPublishTask{}), bot.OwnerID, bot.ID).Select("id").Where("status = ? AND mode = ?", "uncertain", "comment")
	q := publishScope(db, bot.OwnerID, bot.ID).Where("status = ? AND next_at <= ? AND created_at > ?", "queued", now, now.Add(-commentLifetime))
	q = q.Where("task_id NOT IN (?)", unconfirmed)
	if users := pace.blocked(now); len(users) > 0 {
		q = q.Where("user_id NOT IN ?", users)
	}
	if q.Order("next_at,id").Limit(1).Find(&link).Error != nil || link.ID == 0 {
		return time.Second
	}
	var n int64
	if s.fileLease(ctx, cfg).Count(&n).Error != nil || n != 1 {
		return time.Second
	}
	a, err := commentAccess(db, bot, link)
	if errors.Is(err, errStorage) {
		return 3 * time.Second
	}
	pending := db.Model(&link).Where("status = ? AND next_at <= ?", "queued", now)
	if errors.Is(err, errPublishStarting) {
		pending.UpdateColumn("next_at", now.Add(time.Second))
		return 250 * time.Millisecond
	}
	if err == nil && a.Share.MaxClaims > 0 && a.Share.Claims+a.Share.Reserved >= a.Share.MaxClaims {
		// 已占用本人名额的分页或待核对批次可以换用同帖的新入口继续领取。
		var count int64
		if publishScope(db.Model(&model.TgDelivery{}), bot.OwnerID, bot.ID).
			Where("user_id = ? AND comment_task_id = ? AND share_id = ? AND link_code = ? AND mode = ?", link.UserID, link.TaskID, a.Share.ID, a.Share.Code, a.Share.Mode).
			Where("reserved = ? AND waiting = ? AND next_at > ?", true, true, now).Count(&count).Error != nil {
			return 3 * time.Second
		}
		if count == 0 {
			err = errShareUnavailable
		}
	}
	if err != nil {
		// 仍须保留该评论的去重记录和已发送群提示的清理任务。
		pending.UpdateColumn("status", "closed")
		return 250 * time.Millisecond
	}
	// 先标记等待启动。进程意外中断或结果不明时不自动重复投递，用户仍可 /start 补领。
	if pending.UpdateColumn("status", "waiting").RowsAffected != 1 {
		return time.Second
	}
	url := shareURL(bot.Username, link.Code)
	text := fileShort(a.Resource.Title, 128) + "\n仅限你本人使用，请在评论后 24 小时内领取。\n" + url
	_, code, retry := fileCall[struct{}](ctx, s.client, token, "sendMessage", map[string]any{
		"chat_id": link.UserID, "text": text, "protect_content": a.Share.Protect,
		"link_preview_options": map[string]any{"is_disabled": true},
		"reply_markup":         map[string]any{"inline_keyboard": fileKeys{{{"text": "复制领取链接", "copy_text": map[string]string{"text": url}}}}},
	})
	updates := map[string]any{}
	switch code {
	case http.StatusOK:
		pace.sent(link.UserID, 1, time.Now())
		updates["status"] = "sent"
	case http.StatusTooManyRequests:
		delay := time.Duration(max(1, retry)) * time.Second
		db.Model(&link).UpdateColumns(map[string]any{"status": "queued", "next_at": time.Now().UTC().Add(delay)})
		return delay
	default:
		// 未启动或回执不明时保留 waiting，提示用户先查收，按需手动补领。
	}
	// /start 补领不重复在原评论下提示，历史入口也不产生群消息。
	if link.CommentID > 0 && link.NoticeState == "" {
		updates["notice_state"], updates["notice_at"] = "reply", time.Now().UTC()
	}
	if len(updates) > 0 {
		db.Model(&link).UpdateColumns(updates)
	}
	return 250 * time.Millisecond
}
