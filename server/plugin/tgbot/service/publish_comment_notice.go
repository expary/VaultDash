package service

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
)

const commentNoticeLifetime = 5 * time.Second
const commentDeleteWindow = 48 * time.Hour

// 群回复和删除单独调度，避免私信限流拖住清理。重启后优先处理已到期的删除。
func (s *TgBotService) runCommentNotices(ctx context.Context, bot model.TgBot, cfg model.TgFileConfig, token string) {
	delay := time.Second
	for waitFile(ctx, delay) {
		delay = s.processCommentNotice(ctx, bot, cfg, token)
	}
}

func (s *TgBotService) processCommentNotice(ctx context.Context, bot model.TgBot, cfg model.TgFileConfig, token string) time.Duration {
	db := s.db.WithContext(ctx)
	now := time.Now().UTC()
	var link model.TgCommentLink
	q := publishScope(db, bot.OwnerID, bot.ID).Where("notice_state IN ? AND notice_at <= ?", []string{"delete", "reply"}, now)
	if q.Order("notice_state, notice_at, id").Limit(1).Find(&link).Error != nil || link.ID == 0 {
		return time.Second
	}
	var n int64
	if s.fileLease(ctx, cfg).Count(&n).Error != nil || n != 1 {
		return time.Second
	}
	chat, err := strconv.ParseInt(link.DiscussionID, 10, 64)
	pending := db.Model(&link).Where("notice_state = ? AND notice_at <= ?", link.NoticeState, now)
	done := map[string]any{"notice_state": "done", "notice_at": nil}
	if err != nil || chat >= 0 || link.CommentID <= 0 {
		pending.UpdateColumns(done)
		return time.Second
	}
	if link.NoticeState == "delete" {
		// 只删除 sendMessage 返回并核验过的 Bot 消息，绝不使用用户的评论编号。
		if link.NoticeID > link.CommentID && (link.NoticeUntil == nil || now.Before(*link.NoticeUntil)) {
			_, code, retry := fileCall[bool](ctx, s.client, token, "deleteMessage", map[string]any{
				"chat_id": link.DiscussionID, "message_id": link.NoticeID,
			})
			if code == http.StatusTooManyRequests || code == 0 || code >= 500 {
				pending.UpdateColumn("notice_at", time.Now().UTC().Add(time.Duration(max(2, retry))*time.Second))
				return time.Second
			}
		}
		pending.UpdateColumns(done)
		return 100 * time.Millisecond
	}
	// 回复的回执不明时避免重复打扰。用户已删除原评论时，禁止降级为普通群消息。
	if now.Sub(link.CreatedAt) >= commentLifetime {
		pending.UpdateColumns(done)
		return time.Second
	}
	// 避免提示在途时入口恰好到期，清扫先删掉仍需保存撤回编号的行。
	if pending.UpdateColumns(map[string]any{"notice_state": "sending", "notice_until": now.Add(time.Minute)}).RowsAffected != 1 {
		return time.Second
	}
	text := "领取链接已私发，请查看 @" + bot.Username + " 的消息。"
	if link.Status != "sent" {
		text = "请查看私信。若未收到，请打开 @" + bot.Username + "，点击启动或发送 /start 领取。"
	}
	msg, code, retry := fileCall[fileMessage](ctx, s.client, token, "sendMessage", map[string]any{
		"chat_id": link.DiscussionID, "text": text,
		"reply_parameters": map[string]any{"message_id": link.CommentID, "allow_sending_without_reply": false},
	})
	updates := done
	switch code {
	case http.StatusOK:
		if msg.Chat.ID == chat && msg.ID > link.CommentID && msg.From.IsBot && strconv.FormatInt(msg.From.ID, 10) == bot.BotID {
			sent := time.Now().UTC()
			updates = map[string]any{"notice_state": "delete", "notice_id": msg.ID, "notice_at": sent.Add(commentNoticeLifetime), "notice_until": sent.Add(commentDeleteWindow)}
		}
	case http.StatusTooManyRequests:
		updates = map[string]any{"notice_state": "reply", "notice_at": time.Now().UTC().Add(time.Duration(max(1, retry)) * time.Second)}
	}
	write, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	s.db.WithContext(write).Model(&link).Where("notice_state = ?", "sending").UpdateColumns(updates)
	return 250 * time.Millisecond
}
