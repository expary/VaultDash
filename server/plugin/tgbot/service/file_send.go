package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const shareResetReason = "分享已重置，旧链接不能继续领取。"

// 每个 Bot 的发送协程独占一份记录。连续领取不同分享也按同一收件人累计。
type fileDeliveryPace map[string]struct {
	count int
	last  time.Time
	next  time.Time
}

func (p fileDeliveryPace) blocked(now time.Time) []string {
	var users []string
	for user, state := range p {
		if now.Sub(state.last) >= 10*time.Second {
			delete(p, user)
		} else if now.Before(state.next) {
			users = append(users, user)
		}
	}
	return users
}

func (p fileDeliveryPace) sent(user string, count int, now time.Time) time.Time {
	state := p[user]
	state.count += count
	// 少量内容维持原速。相册整组发完，累计到十条才歇一轮，随后恢复原速。
	delay := time.Second
	if state.count >= 10 {
		delay = 4 * time.Second
		state.count = 0
	}
	state.last, state.next = now, now.Add(delay)
	p[user] = state
	return state.next
}

// 每次只领取一个到期批次。重启后重新领取超时任务，按已确认的消息数继续。
func (s *TgBotService) processFileDeliveries(ctx context.Context, bot model.TgBot, cfg model.TgFileConfig, token string, pace fileDeliveryPace) error {
	db := s.db.WithContext(ctx)
	now := time.Now().UTC()
	var job model.TgDelivery
	q := db.Where("owner_id = ? AND bot_record_id = ? AND reserved = ? AND next_at <= ?", bot.OwnerID, bot.ID, true, now)
	// 在选取队首之前跳过需要等待的用户，其他用户仍能领取。
	if users := pace.blocked(now); len(users) > 0 {
		q = q.Where("user_id NOT IN ?", users)
	}
	if q.Order("next_at,id").Limit(1).Find(&job).Error != nil {
		return errStorage
	}
	if job.ID == 0 {
		return nil
	}
	if cfg.Lease != "" {
		var count int64
		if s.fileLease(ctx, cfg).Count(&count).Error != nil || count != 1 {
			return errStorage
		}
	}
	acquired := db.Model(&job).Where("reserved = ? AND next_at <= ?", true, now).UpdateColumns(map[string]any{"status": "sending", "next_at": now.Add(time.Minute)})
	if acquired.Error != nil {
		return errStorage
	}
	if acquired.RowsAffected == 0 {
		return nil
	}
	a, err := accessFileShare(db, bot, job.LinkCode)
	if errors.Is(err, errStorage) {
		return err
	}
	if err != nil || job.Waiting || a.Share.Mode != job.Mode || a.Share.ID != job.ShareID || job.SentCount >= len(job.ItemIDs) {
		return completeFileDelivery(db, &job, "分享已变化或继续领取的时间已过。")
	}
	if err = s.verifyRecipient(ctx, token, a.Share.RequiredChatID, job.UserID); err != nil {
		var retry telegramRateLimit
		if errors.As(err, &retry) {
			return deferFileDelivery(db, &job, max(1, int(retry)))
		}
		if errors.Is(err, errGroupBusy) {
			return deferFileDelivery(db, &job, 5)
		}
		return completeFileDelivery(db, &job, err.Error())
	}
	// 进程可能在 Telegram 已经投递后、数据库确认前停止，不能直接重复发送。
	if job.PendingReceipt {
		return s.pauseUnconfirmed(ctx, token, a, &job)
	}
	ids := job.ItemIDs[job.SentCount:min(job.SentCount+10, len(job.ItemIDs))]
	var found []model.TgResourceItem
	if db.Where("id IN ? AND owner_id = ? AND bot_record_id = ? AND resource_id = ?", ids, bot.OwnerID, bot.ID, job.ResourceID).Find(&found).Error != nil {
		return errStorage
	}
	if len(found) != len(ids) {
		return completeFileDelivery(db, &job, "合集内容已变更，请重新领取。")
	}
	// 以领取时记录的顺序为准。只合并原来属于同一相册的相邻文件。
	index := make(map[uint]model.TgResourceItem, len(found))
	for _, item := range found {
		index[item.ID] = item
	}
	first := index[ids[0]]
	batch := []model.TgResourceItem{first}
	if first.MediaGroupID != "" {
		for _, id := range ids[1:] {
			v := index[id]
			if v.MediaGroupID != first.MediaGroupID || v.SourceChatID != first.SourceChatID {
				break
			}
			batch = append(batch, v)
		}
	}
	if job.Mode == "page" && job.SentCount > job.PageStart && job.SentCount-job.PageStart+len(batch) > 10 {
		return s.pauseFilePage(ctx, token, a, &job)
	}
	// 与重置的释放操作互斥，已换码或已被其他协程接管时不再调用 Telegram。
	started := db.Model(&job).Where("reserved = ? AND status = ? AND pending_receipt = ? AND next_at = ?", true, "sending", false, job.NextAt).
		UpdateColumn("pending_receipt", true)
	if started.Error != nil || started.RowsAffected != 1 {
		return fileResult(started.Error)
	}
	code, retry := s.sendFileBatch(ctx, token, job.UserID, batch, a.Share.Protect)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	job.PendingReceipt = false
	if code == 0 {
		return s.pauseUnconfirmed(ctx, token, a, &job)
	}
	if code != 200 {
		if code == 429 || code >= 500 {
			if job.Attempts < 6 || code == 429 {
				return deferFileDelivery(db, &job, max(retry, 1<<min(job.Attempts, 6)))
			}
		}
		reason := "暂时无法发送，请稍后重新打开分享链接。"
		if code == 400 {
			reason = "原始内容无法发送，请联系资源提供者。"
		} else if code == 403 {
			reason = "用户当前无法接收 Bot 消息。"
		}
		if job.SentCount > 0 && code != 403 {
			job.Waiting = true
			job.Status = "partial"
			job.LastError = reason
			job.NextAt = time.Now().UTC().Add(24 * time.Hour)
			if err := storeFileProgress(db, &job); err != nil {
				return err
			}
		} else if err := completeFileDelivery(db, &job, reason); err != nil {
			return err
		}
		if code != 403 {
			s.fileNotice(ctx, token, job.UserID, job.NoticeID, reason, nil)
		}
		return nil
	}
	next := pace.sent(job.UserID, len(batch), time.Now().UTC())
	job.SentCount += len(batch)
	job.Attempts = 0
	job.LastError = ""
	for _, item := range batch {
		if item.Kind != "text" {
			job.SentFiles++
		}
	}
	if job.SentCount == len(job.ItemIDs) {
		if err := completeFileDelivery(db, &job, ""); err != nil {
			return err
		}
		label := fmt.Sprintf("已发送全部 %d 个文件。", job.SentFiles)
		if job.SentFiles == 0 {
			label = "已发送全部内容。"
		} else if job.Mode == "catalog" {
			label = "已发送所选文件。"
		}
		if job.NoticeID != 0 {
			s.fileNotice(ctx, token, job.UserID, job.NoticeID, fileSummary(a.Resource, "共")+"\n"+label, nil)
		}
		return nil
	}
	if job.Mode == "page" && job.SentCount-job.PageStart >= 10 {
		return s.pauseFilePage(ctx, token, a, &job)
	}
	job.NextAt = next
	job.Status = "queued"
	return storeFileProgress(db, &job)
}

func (s *TgBotService) pauseUnconfirmed(ctx context.Context, token string, a fileAccess, j *model.TgDelivery) error {
	j.PendingReceipt = false
	j.LastError = "本批发送结果未确认，等待用户选择是否重试"
	return s.waitForRecipient(ctx, token, a, j, "本批发送结果未确认。请核对已收到的内容，缺少文件时可在 24 小时内重试，已收到的文件可能重复。", "重试本批")
}

func (s *TgBotService) pauseFilePage(ctx context.Context, token string, a fileAccess, j *model.TgDelivery) error {
	label := fmt.Sprintf("已发送 %d / %d 条内容，24 小时内可继续。", j.SentCount, j.TotalCount)
	return s.waitForRecipient(ctx, token, a, j, label, "继续领取")
}

func (s *TgBotService) waitForRecipient(ctx context.Context, token string, a fileAccess, j *model.TgDelivery, label, button string) error {
	j.Waiting = true
	j.Status = "partial"
	j.NextAt = time.Now().UTC().Add(24 * time.Hour)
	db := s.db.WithContext(ctx)
	if err := storeFileProgress(db, j); err != nil || !j.Waiting {
		return err
	}
	entry := j.EntryCode
	if entry == "" {
		entry = j.LinkCode
	} else {
		label += " 若专属链接已过期，请在原帖重新评论，打开新链接继续领取。"
	}
	keys := fileKeys{{fileAction(button, fmt.Sprintf("out:next:%s:%d", entry, j.ID))}}
	id := s.fileNotice(ctx, token, j.UserID, 0, fileSummary(a.Resource, "共")+"\n"+label, keys)
	if id != 0 {
		return fileResult(db.Model(j).UpdateColumn("notice_id", id).Error)
	}
	return nil
}

func deferFileDelivery(db *gorm.DB, j *model.TgDelivery, seconds int) error {
	j.Attempts++
	j.NextAt = time.Now().UTC().Add(time.Duration(seconds) * time.Second)
	j.Status = "queued"
	j.LastError = "Telegram 暂时不可用，等待重试"
	return storeFileProgress(db, j)
}

func storeFileProgress(db *gorm.DB, j *model.TgDelivery) error {
	return fileTransaction(db, func(tx *gorm.DB) error {
		var share model.TgShare
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id, code").Where("id = ? AND owner_id = ?", j.ShareID, j.OwnerID).Limit(1).Find(&share).Error; err != nil {
			return errStorage
		}
		if share.Code != j.LinkCode {
			return finishFileDelivery(tx, j, shareResetReason)
		}
		return writeFileProgress(tx, j)
	})
}

func writeFileProgress(db *gorm.DB, j *model.TgDelivery) error {
	return mutationResult(db.Model(j).Where("reserved = ?", true).Select("Status", "NextAt", "SentCount", "SentFiles", "LastError", "Attempts", "Waiting", "PendingReceipt", "Reserved", "UpdatedAt").Updates(j))
}

func completeFileDelivery(db *gorm.DB, j *model.TgDelivery, reason string) error {
	return fileTransaction(db, func(tx *gorm.DB) error { return finishFileDelivery(tx, j, reason) })
}

func finishFileDelivery(tx *gorm.DB, j *model.TgDelivery, reason string) error {
	j.Status, j.LastError, j.Waiting, j.Reserved, j.PendingReceipt = "success", reason, false, false, false
	changes := map[string]any{"reserved": gorm.Expr("reserved - 1")}
	if reason == "" {
		changes["claims"] = gorm.Expr("claims + 1")
	} else if j.SentCount > 0 {
		j.Status = "partial"
	} else {
		j.Status = "failed"
	}
	if err := tx.Model(&model.TgShare{}).Where("id = ? AND owner_id = ? AND reserved > 0", j.ShareID, j.OwnerID).UpdateColumns(changes).Error; err != nil {
		return errStorage
	}
	// 仅首次结算能将 reserved 置为 false，重复结算会回滚上面的计数变更。
	return writeFileProgress(tx, j)
}

func fileContent(item model.TgResourceItem) map[string]any {
	fields := map[string]any{}
	if item.Kind == "text" {
		fields["text"] = item.Text
		if json.Valid([]byte(item.Entities)) {
			fields["entities"] = json.RawMessage(item.Entities)
		}
		return fields
	}
	if item.Caption != "" {
		fields["caption"] = item.Caption
		if json.Valid([]byte(item.CaptionEntities)) {
			fields["caption_entities"] = json.RawMessage(item.CaptionEntities)
		}
	}
	var options mediaOptions
	_ = json.Unmarshal([]byte(item.MediaJSON), &options)
	if options.Spoiler {
		fields["has_spoiler"] = true
	}
	if options.CaptionAbove {
		fields["show_caption_above_media"] = true
	}
	return fields
}

// copyMessage 只承诺返回 MessageId。如果响应还包含目标聊天，也必须匹配。
type copyReceipt struct {
	ID   int64 `json:"message_id"`
	Chat *struct {
		ID int64 `json:"id"`
	} `json:"chat"`
}

func (r copyReceipt) valid(chat string) bool {
	return r.ID > 0 && (r.Chat == nil || strconv.FormatInt(r.Chat.ID, 10) == chat)
}

func (s *TgBotService) sendFileBatch(ctx context.Context, token, user string, batch []model.TgResourceItem, protect bool) (int, int) {
	target, _ := strconv.ParseInt(user, 10, 64)
	if len(batch) > 1 {
		// copyMessages 会悄悄跳过已删除消息。按同一 Bot 保存的文件引用重建相册，避免错位。
		media := make([]map[string]any, 0, len(batch))
		for _, item := range batch {
			fields := fileContent(item)
			fields["type"], fields["media"] = item.Kind, item.FileID
			media = append(media, fields)
		}
		result, code, retry := fileCall[[]publishReceipt](ctx, s.client, token, "sendMediaGroup", map[string]any{"chat_id": target, "protect_content": protect, "media": media})
		if code == http.StatusOK && !validMessageReceipts(result, len(batch), user) {
			return 0, 0 // 部分内容可能已送达，交给收件人核对。
		}
		return code, retry
	}
	item := batch[0]
	if item.MessageID > 0 {
		receipt, code, retry := fileCall[copyReceipt](ctx, s.client, token, "copyMessage", map[string]any{"chat_id": target, "from_chat_id": item.ChatID, "message_id": item.MessageID, "protect_content": protect})
		if code == http.StatusOK && !receipt.valid(user) {
			return 0, 0
		}
		if code != 400 {
			return code, retry
		}
	}
	methods := map[string]string{"document": "sendDocument", "photo": "sendPhoto", "video": "sendVideo", "audio": "sendAudio", "voice": "sendVoice", "animation": "sendAnimation", "video_note": "sendVideoNote", "text": "sendMessage"}
	method := methods[item.Kind]
	if method == "" {
		return 400, 0
	}
	fields := fileContent(item)
	fields["chat_id"], fields["protect_content"] = target, protect
	if item.Kind != "text" {
		fields[item.Kind] = item.FileID
	}
	receipt, code, retry := fileCall[publishReceipt](ctx, s.client, token, method, fields)
	if code == http.StatusOK && !validMessageReceipts([]publishReceipt{receipt}, 1, user) {
		return 0, 0
	}
	return code, retry
}
