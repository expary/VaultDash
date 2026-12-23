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
		if err := scope().Where("chat_id = ? AND status IN ?", f.ChannelID, []string{"waiting", "queued", "sending", "success"}).
			Where("post_id = ? OR (post_id = 0 AND pending_receipt = ? AND status = ?)", postID, true, "sending").Order("post_id DESC").Limit(1).Find(&task).Error; err != nil {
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
	link := model.TgCommentLink{OwnerID: bot.OwnerID, BotRecordID: bot.ID, TaskID: task.ID, PostID: postID, UserID: user, Code: "C_" + randomFileCode()[2:], Status: "queued", CreatedAt: now, NextAt: now}
	// 唯一键也覆盖 offset 提交失败后的更新重放。过期后允许重新评论领取。
	if err := publishScope(db, bot.OwnerID, bot.ID).Where("task_id = ? AND user_id = ? AND created_at <= ?", task.ID, user, now.Add(-commentLifetime)).Delete(&model.TgCommentLink{}).Error; err != nil {
		return true, errStorage
	}
	return true, fileResult(db.Clauses(clause.OnConflict{DoNothing: true}).Create(&link).Error)
}

// 发送和点击时均校验任务、目标、订阅、资源及冻结的分享，不能借新分享复活旧帖子。
func commentAccess(db *gorm.DB, bot model.TgBot, link model.TgCommentLink) (fileAccess, error) {
	var a fileAccess
	scope := func() *gorm.DB { return publishScope(db, bot.OwnerID, bot.ID) }
	var task model.TgPublishTask
	if err := scope().Where("id = ? AND mode = ? AND status IN ?", link.TaskID, "comment", []string{"success", "waiting", "sending", "queued"}).Limit(1).Find(&task).Error; err != nil {
		return a, errStorage
	}
	if task.PostID == 0 && task.PendingReceipt && task.Status == "sending" {
		return a, errPublishStarting
	}
	if task.ID == 0 || task.PostID != link.PostID || task.ShareID == 0 || task.DiscussionID == "" {
		return a, errShareUnavailable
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
	if err := publishScope(db, bot.OwnerID, bot.ID).Where("user_id = ? AND code = ? AND created_at > ?", user, code, time.Now().UTC().Add(-commentLifetime)).Limit(1).Find(&link).Error; err != nil {
		return fileAccess{}, errStorage
	}
	if link.ID == 0 || link.Code != code {
		return fileAccess{}, errShareUnavailable
	}
	return commentAccess(db, bot, link)
}

// 不在讨论组提示谁尚未启动 Bot。只有本人私聊 /start 才能唤醒自己的待发入口。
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
	q := publishScope(db, bot.OwnerID, bot.ID).Where("status = ? AND next_at <= ? AND created_at > ?", "queued", now, now.Add(-commentLifetime))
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
	if err != nil || a.Share.MaxClaims > 0 && a.Share.Claims+a.Share.Reserved >= a.Share.MaxClaims {
		pending.Delete(&link)
		return 250 * time.Millisecond
	}
	// 先标记等待启动。进程意外中断或结果不明时不自动重复投递，用户仍可 /start 补领。
	if pending.UpdateColumn("status", "waiting").RowsAffected != 1 {
		return time.Second
	}
	text := fileShort(a.Resource.Title, 128) + "\n仅限你本人使用，请在评论后 24 小时内领取。\n" + shareURL(bot.Username, link.Code)
	_, code, retry := fileCall[struct{}](ctx, s.client, token, "sendMessage", map[string]any{
		"chat_id": link.UserID, "text": text, "protect_content": a.Share.Protect,
		"link_preview_options": map[string]any{"is_disabled": true},
	})
	switch code {
	case http.StatusOK:
		pace.sent(link.UserID, 1, time.Now())
		db.Model(&link).UpdateColumn("status", "sent")
	case http.StatusTooManyRequests:
		delay := time.Duration(max(1, retry)) * time.Second
		db.Model(&link).UpdateColumns(map[string]any{"status": "queued", "next_at": time.Now().UTC().Add(delay)})
		return delay
	}
	return 250 * time.Millisecond
}
