package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const publishLeaseTime = 2 * time.Minute
const publishWaitTime = 5 * time.Minute

var errPublishState = errors.New("任务状态已变化，请刷新后重试")

// 同一接收器同时处理收录和频道回执，必须在提交 update offset 之前写入。
func (s *TgBotService) recordPublishForward(ctx context.Context, bot model.TgBot, m *fileMessage) error {
	o := m.ForwardOrigin
	if !m.AutomaticForward || o == nil || o.Type != "channel" || o.Chat.Type != "channel" || o.Chat.ID >= 0 || o.MessageID <= 0 || m.Chat.Type != "supergroup" || m.Chat.ID >= 0 || m.ID <= 0 {
		return nil
	}
	if m.SenderChat != nil && m.SenderChat.ID != o.Chat.ID {
		return nil
	}
	db := s.db.WithContext(ctx)
	f := model.TgPublishForward{OwnerID: bot.OwnerID, BotRecordID: bot.ID, ChannelID: strconv.FormatInt(o.Chat.ID, 10), DiscussionID: strconv.FormatInt(m.Chat.ID, 10), PostID: o.MessageID, ReplyID: m.ID}
	// 只接受已确认主帖，或主帖请求发出后、响应落库前的事件。乱序时也按完整键匹配。
	var n int64
	err := publishScope(db.Model(&model.TgPublishTask{}), bot.OwnerID, bot.ID).
		Where("chat_id = ? AND discussion_id = ? AND mode IN ? AND reply_id = 0", f.ChannelID, f.DiscussionID, []string{"video", "media", "comment"}).
		Where("(post_id = ? AND status IN ?) OR (post_id = 0 AND pending_receipt = ? AND status IN ?)", f.PostID, []string{"waiting", "queued", "sending", "failed"}, true, []string{"sending", "uncertain"}).Count(&n).Error
	if err != nil || n == 0 {
		return fileResult(err)
	}
	return fileResult(db.Clauses(clause.OnConflict{DoNothing: true}).Create(&f).Error)
}

// 已发主帖优先完成转发和回复，即便下一次轮询尚未到期，也不能插入下一条主帖。
// 回执不明时等待人工核对，明确失败的任务保留重试入口，不会阻塞后续任务。
func publishHead(db *gorm.DB, now time.Time) *gorm.DB {
	return db.Model(&model.TgPublishTask{}).
		Where("status = 'sending' OR (status = 'uncertain' AND pending_receipt = ?) OR (status IN ? AND (post_id > 0 OR next_at <= ?))", true, []string{"queued", "waiting"}, now).
		Order("CASE WHEN status = 'sending' THEN 0 WHEN status = 'uncertain' THEN 1 WHEN post_id > 0 THEN 2 ELSE 3 END, scheduled_at, id").Limit(1)
}

func publishHeads(db *gorm.DB, now time.Time) *gorm.DB {
	// 先筛选到期的目标，再为每个目标取一项。脚本可以先预约更晚的任务，ID 只用来打破同一时点的平局。
	due := db.Model(&model.TgPublishTask{}).Distinct("target_id").Where("status IN ? AND next_at <= ?", []string{"queued", "waiting", "sending"}, now)
	first := publishHead(db, now).Select("id").Where("target_id = due.target_id")
	return db.Table("(?) AS due", due).Select("(?)", first)
}

func (s *TgBotService) RunPublishTasks(ctx context.Context) {
	slots := make(chan struct{}, 4)
	var workers sync.WaitGroup
	defer workers.Wait()
	cleanup := time.Time{}
	for ctx.Err() == nil {
		now := time.Now().UTC()
		if now.After(cleanup) {
			s.db.WithContext(ctx).Where("created_at < ?", now.Add(-7*24*time.Hour)).Delete(&model.TgPublishForward{})
			// 领取过期不影响已发提示的撤回。旧记录按最迟可能发送时间保留。
			cleanupCommentLinks(s.db.WithContext(ctx), now)
			cleanup = now.Add(time.Hour)
		}
		if len(slots) < cap(slots) {
			var tasks []model.TgPublishTask
			// 按目标串行。等待讨论组时释放工作线程，其他目标可以独立继续。
			db := s.db.WithContext(ctx)
			heads := publishHeads(db, now)
			if db.Where("status IN ? AND id IN (?) AND next_at <= ?", []string{"queued", "waiting", "sending"}, heads, now).Order("next_at,id").Limit(16).Find(&tasks).Error == nil {
				for _, t := range tasks {
					if len(slots) == cap(slots) {
						break
					}
					if !s.claimPublish(ctx, &t) {
						continue
					}
					slots <- struct{}{}
					workers.Go(func() { defer func() { <-slots }(); s.processPublish(ctx, t) })
				}
			}
		}
		if !waitFile(ctx, time.Second) {
			return
		}
	}
}
func cleanupCommentLinks(db *gorm.DB, now time.Time) {
	db.Where("created_at <= ?", now.Add(-commentLifetime)).
		Where("notice_state IS NULL OR notice_state NOT IN ? OR notice_until <= ? OR (notice_until IS NULL AND created_at <= ?)", []string{"sending", "delete"}, now, now.Add(-commentLifetime-commentDeleteWindow)).
		Delete(&model.TgCommentLink{})
}

func (s *TgBotService) claimPublish(ctx context.Context, t *model.TgPublishTask) bool {
	claimed := false
	err := fileTransaction(s.db.WithContext(ctx), func(tx *gorm.DB) error {
		var target model.TgPublishTarget
		if publishScope(tx.Clauses(clause.Locking{Strength: "UPDATE"}), t.OwnerID, t.BotRecordID).Where("id = ?", t.TargetID).Take(&target).Error != nil {
			return errPublishState
		}
		now := time.Now().UTC()
		head := publishHead(tx, now).Where("target_id = ?", t.TargetID)
		var row model.TgPublishTask
		if publishScope(head, t.OwnerID, t.BotRecordID).Take(&row).Error != nil || row.ID != t.ID || row.NextAt.After(now) ||
			!slices.Contains([]string{"queued", "waiting", "sending"}, row.Status) {
			return errPublishState
		}
		if missedPublishSlot(row, now) {
			return rescheduleMissedPost(tx, row, now)
		}
		if target.AvailableAt != nil && target.AvailableAt.After(now) && row.Status != "sending" {
			return mutationResult(tx.Model(&row).Where("status = ? AND next_at <= ?", row.Status, now).UpdateColumn("next_at", target.AvailableAt))
		}
		lease := randomFileCode()
		if tx.Model(&row).Where("status = ? AND next_at <= ? AND lease = ?", row.Status, now, row.Lease).Updates(map[string]any{"status": "sending", "lease": lease, "next_at": now.Add(publishLeaseTime)}).RowsAffected != 1 {
			return errPublishState
		}
		row.Lease = lease
		row.Status = "sending"
		*t = row
		claimed = true
		return nil
	})
	return err == nil && claimed
}
func publishLease(db *gorm.DB, t model.TgPublishTask) *gorm.DB {
	return publishScope(db.Model(&model.TgPublishTask{}), t.OwnerID, t.BotRecordID).Where("id = ? AND status = ? AND lease = ?", t.ID, "sending", t.Lease)
}

func publishDelay(t model.TgPublishTask) time.Duration {
	return time.Duration(max(1, t.IntervalSeconds)) * time.Second
}

// 已确认的图片和视频数量必须恰好落在某一组的开头。读取、重发和人工确认共用同一份快照。
func nextPublishReply(t model.TgPublishTask) ([]uint, int, error) {
	if t.SentPhotos < 0 || t.SentPhotos > len(t.ReplyPhotoIDs) || t.SentVideos < 0 || t.SentVideos > len(t.VideoIDs) {
		return nil, 0, errPublishState
	}
	if t.ReplyBatches == nil {
		// 旧任务可能已逐条发出部分媒体，不能按当前仓库重新分组。
		switch {
		case t.SentPhotos < len(t.ReplyPhotoIDs) && t.SentVideos == 0:
			return t.ReplyPhotoIDs[t.SentPhotos : t.SentPhotos+1], 1, nil
		case t.SentPhotos == len(t.ReplyPhotoIDs) && t.SentVideos < len(t.VideoIDs):
			return t.VideoIDs[t.SentVideos : t.SentVideos+1], 0, nil
		default:
			return nil, 0, errPublishState
		}
	}
	isPhoto := make(map[uint]bool, len(t.ReplyPhotoIDs)+len(t.VideoIDs))
	for _, id := range t.ReplyPhotoIDs {
		isPhoto[id] = true
	}
	for _, id := range t.VideoIDs {
		isPhoto[id] = false
	}
	var next []uint
	var photos, videos, count int
	for _, ids := range t.ReplyBatches {
		if len(ids) == 0 || len(ids) > 10 {
			return nil, 0, errPublishState
		}
		n := 0
		for _, id := range ids {
			photo, ok := isPhoto[id]
			if !ok {
				return nil, 0, errPublishState
			}
			delete(isPhoto, id)
			if photo {
				n++
			}
		}
		if photos == t.SentPhotos && videos == t.SentVideos {
			next, count = ids, n
		}
		photos += n
		videos += len(ids) - n
	}
	if next == nil || photos != len(t.ReplyPhotoIDs) || videos != len(t.VideoIDs) {
		return nil, 0, errPublishState
	}
	return next, count, nil
}

func publishAdvance(t *model.TgPublishTask, id int64, now time.Time) error {
	t.Status = "queued"
	t.LastError = ""
	t.NextAt = now.Add(publishDelay(*t))
	t.PendingReceipt = false
	if t.PostID == 0 {
		t.PostID = id
		t.PostedAt = &now
		if t.DiscussionID == "" {
			t.ReplyID = id
		} else if t.Mode == "comment" || len(t.ReplyPhotoIDs)+len(t.VideoIDs) > 0 {
			t.WaitSince = &now
			t.Status = "waiting"
		}
	} else {
		ids, photos, err := nextPublishReply(*t)
		if err != nil {
			return err
		}
		t.SentPhotos += photos
		t.SentVideos += len(ids) - photos
	}
	if t.Status != "waiting" && t.SentPhotos == len(t.ReplyPhotoIDs) && t.SentVideos == len(t.VideoIDs) {
		t.Status = "success"
	}
	return nil
}
func publishProgress(t model.TgPublishTask, advanceVersion bool) map[string]any {
	// 同一条回复重发后也可能再次待核对，不能只按状态和已发送数量判断是否为同一次操作。
	if advanceVersion {
		t.Version++
	}
	return map[string]any{
		"post_id": t.PostID, "reply_id": t.ReplyID, "posted_at": t.PostedAt, "wait_since": t.WaitSince,
		"sent_photos": t.SentPhotos, "sent_videos": t.SentVideos, "status": t.Status, "last_error": t.LastError, "lease": "",
		"pending_receipt": t.PendingReceipt, "next_at": t.NextAt, "dedupe_key": t.DedupeKey, "version": t.Version,
	}
}

// 自动回执和人工确认共用目标冷却时间，不能缩短已经生效的限流等待。
func pacePublishTarget(tx *gorm.DB, t model.TgPublishTask) error {
	return fileResult(publishScope(tx.Model(&model.TgPublishTarget{}), t.OwnerID, t.BotRecordID).
		Where("id = ? AND (available_at IS NULL OR available_at < ?)", t.TargetID, t.NextAt).
		UpdateColumn("available_at", t.NextAt).Error)
}

func (s *TgBotService) finishPublish(t model.TgPublishTask, pace bool) {
	// 即使数据库在网络成功后中断，pending_receipt 仍然保留，过期恢复不会自动重发。
	_ = fileTransaction(s.db, func(tx *gorm.DB) error {
		if pace {
			if err := pacePublishTarget(tx, t); err != nil {
				return err
			}
		}
		// 等待接收器或同一条讨论组转发时，轮询不会使用户刚打开的取消对话框失效。
		polling := !pace && (t.Status == "waiting" || t.Status == "queued")
		return mutationResult(publishLease(tx, t).Updates(publishProgress(t, !polling)))
	})
}
func (s *TgBotService) resolvePublishForward(ctx context.Context, t *model.TgPublishTask) bool {
	if t.PostID == 0 || t.ReplyID > 0 || t.DiscussionID == "" {
		return true
	}
	var f model.TgPublishForward
	err := publishScope(s.db.WithContext(ctx), t.OwnerID, t.BotRecordID).Where("channel_id = ? AND discussion_id = ? AND post_id = ?", t.ChatID, t.DiscussionID, t.PostID).Limit(1).Find(&f).Error
	if err == nil && f.ReplyID > 0 {
		t.ReplyID = f.ReplyID
		return true
	}
	now := time.Now().UTC()
	t.Status = "waiting"
	t.LastError = ""
	t.NextAt = now.Add(3 * time.Second)
	if t.WaitSince == nil || now.Sub(*t.WaitSince) >= publishWaitTime {
		t.Status = "failed"
		t.LastError = "未收到该帖的讨论组自动转发，检查绑定和接收器后可重试，不会重发主帖"
	}
	s.finishPublish(*t, false)
	return false
}

// 复核本地开关和资源归属，按已确认的顺序读取媒体。模板快照不会随之后的修改被替换。
func publishItems(db *gorm.DB, t model.TgPublishTask, bot model.TgBot) ([]model.TgResourceItem, error) {
	scope := func() *gorm.DB { return publishScope(db, t.OwnerID, t.BotRecordID) }
	var target model.TgPublishTarget
	var rule model.TgPublishRule
	var r model.TgResource
	var n int64
	if scope().Where("id = ? AND enabled = ?", t.TargetID, true).Take(&target).Error != nil || target.ChatID != t.ChatID || target.DiscussionID != t.DiscussionID {
		return nil, errors.New("目标已停用或讨论组绑定已变更")
	}
	// 直接手动发布无需绑定规则。自动发布和按规则提交的任务仍需复核原有订阅。
	if t.Automatic || t.RuleID != 0 {
		if t.RuleID == 0 || scope().Where("id = ? AND target_id = ? AND enabled = ?", t.RuleID, t.TargetID, true).Take(&rule).Error != nil || t.Automatic && !rule.Automatic {
			return nil, errors.New("分发规则已停用或自动发布已关闭")
		}
	}
	if scope().Where("id = ? AND status = ?", t.ResourceID, "ready").Take(&r).Error != nil || scope().Model(&model.TgWarehouse{}).Where("id = ? AND enabled = ?", r.WarehouseID, true).Count(&n).Error != nil || n != 1 {
		return nil, errors.New("资源或仓库已停用或删除")
	}
	if t.ShareID != 0 {
		var share model.TgShare
		if scope().Where("resource_id = ? AND id = ?", r.ID, t.ShareID).Take(&share).Error != nil || !canReceiveShare(share) || shareURL(bot.Username, share.Code) != t.ShareURL || share.MaxClaims > 0 && share.Claims+share.Reserved >= share.MaxClaims {
			return nil, errShareUnavailable
		}
	}
	ids := t.PhotoIDs
	if t.PostID != 0 {
		var err error
		ids, _, err = nextPublishReply(t)
		if err != nil {
			return nil, err
		}
	} else {
		if t.ReplyBatches != nil && len(t.ReplyBatches)+len(t.ReplyPhotoIDs)+len(t.VideoIDs) > 0 {
			if _, _, err := nextPublishReply(t); err != nil {
				return nil, errPublishMedia
			}
		}
		for _, replies := range [][]uint{t.ReplyPhotoIDs, t.VideoIDs} {
			if len(replies) > 0 && (scope().Model(&model.TgResourceItem{}).Where("resource_id = ? AND id IN ?", r.ID, replies).Count(&n).Error != nil || int(n) != len(replies)) {
				return nil, errPublishMedia
			}
		}
	}
	var data []model.TgResourceItem
	if len(ids) == 0 || scope().Where("resource_id = ? AND id IN ?", r.ID, ids).Find(&data).Error != nil || len(data) != len(ids) {
		return nil, errPublishMedia
	}
	slices.SortFunc(data, func(a, b model.TgResourceItem) int { return slices.Index(ids, a.ID) - slices.Index(ids, b.ID) })
	return data, nil
}
func (s *TgBotService) processPublish(ctx context.Context, t model.TgPublishTask) {
	fail := func(err error) { t.Status = "failed"; t.LastError = err.Error(); s.finishPublish(t, false) }
	uncertain := func() {
		t.PendingReceipt = true
		t.Status = "uncertain"
		t.LastError = "Telegram 发送结果不明，请核对目标后确认已发或明确重发"
		s.finishPublish(t, false)
	}
	if t.PendingReceipt {
		uncertain()
		return
	}
	// 回执不明优先交由人工处理。已知尚未发出的步骤可安全等待接收器恢复。
	receiverReady := func(db *gorm.DB) bool {
		if t.DiscussionID == "" && t.ShareID == 0 {
			return true
		}
		err := publishReceiverState(db, t.OwnerID, t.BotRecordID)
		if err == nil {
			return true
		}
		if !errors.Is(err, errPublishStarting) {
			fail(err)
			return false
		}
		now := time.Now().UTC()
		t.Status = "queued"
		t.NextAt = now.Add(10 * time.Second)
		t.LastError = err.Error()
		if t.PostID != 0 && t.ReplyID == 0 {
			// 接收器离线期间无法获取自动转发，不消耗等待回执的窗口。
			t.WaitSince = &now
		}
		s.finishPublish(t, false)
		return false
	}
	if !receiverReady(s.db.WithContext(ctx)) || !s.resolvePublishForward(ctx, &t) {
		return
	}
	// 评论私发这里只记录讨论组根消息，读者评论后再逐条回复。
	if t.Mode == "comment" && t.PostID > 0 {
		t.Status, t.LastError = "success", ""
		s.finishPublish(t, false)
		return
	}
	work, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	defer func() { cancel(); <-done }()
	go func(snapshot model.TgPublishTask) {
		defer close(done)
		for waitFile(work, 30*time.Second) {
			if publishLease(s.db.WithContext(work), snapshot).UpdateColumn("next_at", time.Now().UTC().Add(publishLeaseTime)).RowsAffected != 1 {
				cancel()
				return
			}
		}
	}(t)
	bot, err := s.findBot(work, t.OwnerID, t.BotRecordID)
	if err != nil {
		fail(err)
		return
	}
	id, raw, err := s.openToken(bot.SealedToken)
	defer clear(raw)
	if err != nil || id != bot.BotID {
		fail(errToken)
		return
	}
	token := string(raw)
	db := s.db.WithContext(work)
	items, err := publishItems(db, t, bot)
	if err != nil {
		fail(err)
		return
	}
	handleTelegramError := func(err error) {
		var retry telegramRateLimit
		if !errors.As(err, &retry) {
			fail(err)
			return
		}
		t.Status = "queued"
		t.LastError = "Telegram 限流，稍后自动重试"
		t.NextAt = time.Now().UTC().Add(time.Duration(max(1, retry)) * time.Second)
		s.finishPublish(t, true)
	}
	msg, err := s.preparePublishMessage(work, token, t, items)
	if err != nil {
		handleTelegramError(err)
		return
	}
	defer msg.close()
	target, err := s.inspectPublishTargetForTask(work, bot, token, t.ChatID, &t)
	if err != nil {
		handleTelegramError(err)
		return
	}
	if target.DiscussionID != t.DiscussionID {
		fail(errors.New("频道讨论组已变更，停止发送"))
		return
	}
	if _, err := publishItems(db, t, bot); err != nil {
		fail(err)
		return
	}
	if !receiverReady(db) {
		return
	}
	// 获取媒体和检查目标权限也可能跨过下一时点，在实际发送之前再次核对。
	now := time.Now().UTC()
	if missedPublishSlot(t, now) {
		_ = fileTransaction(db, func(tx *gorm.DB) error { return rescheduleMissedPost(tx, t, now) })
		return
	}
	if publishLease(db, t).Where("next_at > ? AND pending_receipt = ?", now, false).UpdateColumn("pending_receipt", true).RowsAffected != 1 {
		return
	}
	messageID, code, retry := msg.send(work, s.client, token)
	switch {
	case code == http.StatusOK && messageID > 0:
		if err := publishAdvance(&t, messageID, time.Now().UTC()); err != nil {
			uncertain()
			return
		}
		s.finishPublish(t, true)
	case code == http.StatusTooManyRequests:
		handleTelegramError(telegramRateLimit(retry))
	case code >= 400 && code < 500:
		fail(fmt.Errorf("Telegram 拒绝发送（%d），请检查媒体、权限或原帖是否仍存在", code))
	default:
		uncertain()
	}
}

func (s *TgBotService) UpdateTgPublishTask(ctx context.Context, owner uint, in request.TgPublishAction) error {
	return fileTransaction(s.db.WithContext(ctx), func(tx *gorm.DB) error {
		var t model.TgPublishTask
		// 与调度器保持先更新目标、再写任务的顺序。下方按版本和状态提交，失配时整笔回滚。
		if err := tx.Where("owner_id = ? AND id = ?", owner, in.ID).Take(&t).Error; err != nil {
			return fileResult(err)
		}
		if in.Version == 0 || in.Version != t.Version {
			return errPublishState
		}
		old, now := t.Status, time.Now().UTC()
		t.LastError = ""
		t.NextAt = now
		switch {
		case in.Action == "cancel" && slices.Contains([]string{"queued", "waiting", "failed", "uncertain"}, old):
			t.Status = "cancelled"
			if t.PostID == 0 && !t.PendingReceipt {
				t.DedupeKey = nil
			}
		case in.Action == "retry" && old == "failed", in.Action == "resend" && old == "uncertain":
			t.Status = "queued"
			t.PendingReceipt = false
			if t.PostID > 0 && t.ReplyID == 0 && t.DiscussionID != "" {
				t.Status = "waiting"
				t.WaitSince = &now
			}
		case in.Action == "confirm" && old == "uncertain":
			if t.PostID == 0 && in.MessageID <= 0 {
				return errors.New("请填写已发送的主帖首条消息 ID")
			}
			if err := publishAdvance(&t, in.MessageID, now); err != nil {
				return err
			}
			if err := pacePublishTarget(tx, t); err != nil {
				return err
			}
		default:
			return errPublishState
		}
		result := tx.Model(&t).Where("status = ? AND version = ?", old, in.Version).Updates(publishProgress(t, true))
		if result.Error == nil && result.RowsAffected == 0 {
			return errPublishState
		}
		return fileResult(result.Error)
	})
}
