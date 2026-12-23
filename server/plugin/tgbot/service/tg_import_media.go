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
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"gorm.io/gorm"
)

var (
	errImportBusy    = errors.New("同一请求正在处理或等待重试，请稍后用原清单重试")
	errImportReceipt = errors.New("转发回执未确认，请先核对仓库中的临时消息")
	errImportCleanup = errors.New("临时转发尚未清理，请核对仓库权限后用原清单重试")
)

const importLeaseTime = 2 * time.Minute

func unconfirmedImport(source int64, attempt uint) error {
	return fmt.Errorf("%w。原消息编号 %d，确认可重新转发后，使用原清单并设置 confirmForward=%d", errImportReceipt, source, attempt)
}

func importLease(db *gorm.DB, task model.TgImportTask) *gorm.DB {
	return db.Model(&model.TgImportTask{}).Where("id = ? AND status = ? AND lease = ?", task.ID, "sending", task.Lease)
}

func claimImport(db *gorm.DB, task *model.TgImportTask) bool {
	if task.ID == 0 {
		return false
	}
	now := time.Now().UTC()
	previous := task.Lease
	task.Lease = randomFileCode()
	// 核对后再抢占时，旧快照不能确认期间发生的另一次转发。
	return db.Model(task).Where("status IN ? AND (next_at IS NULL OR next_at <= ?)", []string{"queued", "failed", "sending"}, now).
		Where("lease = ? AND pending_message_id = ?", previous, task.PendingMessageID).
		Where("forward_attempt = ? AND pending_source_id = ?", task.ForwardAttempt, task.PendingSourceID).
		Updates(map[string]any{"status": "sending", "lease": task.Lease, "next_at": now.Add(importLeaseTime), "pending_source_id": 0}).RowsAffected == 1
}

func releaseImport(ctx context.Context, db *gorm.DB, task model.TgImportTask, err error) {
	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	var rate telegramRateLimit
	delay := 0
	if errors.As(err, &rate) {
		delay = max(1, int(rate))
	} else if errors.Is(err, errImportCleanup) {
		delay = 30
	}
	// 避免写入数据库或网络原始错误。
	reason := "导入未完成，请用原清单重试"
	if err == nil {
		reason = "临时转发已清理，请用原清单继续导入"
	} else if errors.Is(err, errImportReceipt) || errors.Is(err, errImportCleanup) || rate != 0 {
		reason = err.Error()
	}
	importLease(db.WithContext(stop), task).Updates(map[string]any{"status": "failed", "lease": "", "last_error": reason, "next_at": time.Now().UTC().Add(time.Duration(delay) * time.Second)})
}

// 只恢复清理，不替调用方继续导入或发布。与原清单重试共用租约，活跃任务不会被抢占。
func (s *TgBotService) cleanupImportCopy(ctx context.Context) {
	db, now := s.db.WithContext(ctx), time.Now().UTC()
	var task model.TgImportTask
	q := db.Where("pending_message_id > 0 AND pending_source_id = 0 AND pending_until > ? AND next_at <= ?", now, now).
		Where("status IN ?", []string{"failed", "sending"}).Order("next_at,id").Limit(1).Find(&task)
	if q.Error != nil || q.RowsAffected == 0 || !claimImport(db, &task) {
		return
	}
	err := errImportCleanup
	defer func() { releaseImport(ctx, s.db, task, err) }()
	var warehouse model.TgWarehouse
	if db.Select("id").Where("id = ? AND owner_id = ? AND bot_record_id = ? AND chat_id = ?",
		task.WarehouseID, task.OwnerID, task.BotRecordID, task.PendingChatID).Take(&warehouse).Error != nil {
		return
	}
	bot, lookupErr := s.findBot(ctx, task.OwnerID, task.BotRecordID)
	if lookupErr != nil {
		return
	}
	id, raw, tokenErr := s.openToken(bot.SealedToken)
	defer clear(raw)
	if tokenErr != nil || id != bot.BotID {
		return
	}
	err = s.clearImportCopy(ctx, task, string(raw), true)
}

func (s *TgBotService) importMedia(ctx context.Context, task model.TgImportTask, chat, token string, refs []request.TgImportMessageReq, sources map[int64]bool) ([]model.TgResourceItem, error) {
	db := s.db.WithContext(ctx)
	var saved []model.TgImportItem
	if db.Where("task_id = ? AND owner_id = ? AND bot_record_id = ?", task.ID, task.OwnerID, task.BotRecordID).Order("position").Find(&saved).Error != nil || len(saved) > len(refs) {
		return nil, errStorage
	}
	items := make([]model.TgResourceItem, len(refs))
	for i, ref := range refs {
		var msg fileMessage
		if i < len(saved) {
			if saved[i].Position != i+1 || json.Unmarshal([]byte(saved[i].Media), &msg) != nil {
				return nil, errStorage
			}
		} else {
			var err error
			task.ForwardAttempt++
			msg, err = s.forwardImport(ctx, task, chat, token, i+1, ref.MessageID, sources)
			if err != nil {
				return nil, err
			}
		}
		item := msg.item()
		if item.Kind == "" || item.FileID == "" {
			return nil, errors.New("消息不包含可入库的媒体")
		}
		item.OwnerID, item.BotRecordID, item.Position = task.OwnerID, task.BotRecordID, i+1
		item.SourceChatID, item.SourceMessageID, item.MediaGroupID = chat, ref.MessageID, ref.MediaGroupID
		// file_id 属于托管 Bot。发放时直接使用，不引用已撤回的消息或可编辑的外部原件。
		items[i] = item
	}
	return items, nil
}

// copyMessage 只返回 MessageId。forwardMessage 返回完整媒体，只在同一私密仓库内操作。
func (s *TgBotService) forwardImport(ctx context.Context, task model.TgImportTask, chat, token string, position int, source int64, sources map[int64]bool) (fileMessage, error) {
	var empty fileMessage
	// 发出请求前先落库。进程即使没有机会记录错误，重启后也会要求人工核对。
	if ctx.Err() != nil || importLease(s.db.WithContext(ctx), task).
		Where("pending_message_id = 0 AND pending_source_id = 0 AND forward_attempt = ?", task.ForwardAttempt-1).
		Updates(map[string]any{"pending_source_id": source, "forward_attempt": task.ForwardAttempt, "next_at": time.Now().UTC().Add(importLeaseTime)}).RowsAffected != 1 {
		return empty, errImportBusy
	}
	msg, code, retry := fileCall[fileMessage](ctx, s.client, token, "forwardMessage", map[string]any{"chat_id": chat, "from_chat_id": chat, "message_id": source, "disable_notification": true})
	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if code >= 400 && code < 500 {
		if err := mutationResult(importLease(s.db.WithContext(work), task).UpdateColumn("pending_source_id", 0)); err != nil {
			return empty, err
		}
		if code == http.StatusTooManyRequests {
			return empty, telegramRateLimit(retry)
		}
		return empty, errors.New("无法转发仓库消息，请检查消息编号、内容保护和 Bot 权限")
	}
	if code != http.StatusOK || msg.ID <= source || sources[msg.ID] || strconv.FormatInt(msg.Chat.ID, 10) != chat {
		return empty, unconfirmedImport(source, task.ForwardAttempt)
	}
	// 客户端断开也要记录并清理已确认的副本。断点只存生成资源所需的字段。
	media := fileMessage{Photo: msg.Photo, Video: msg.Video, Animation: msg.Animation, Voice: msg.Voice, VideoNote: msg.VideoNote, Audio: msg.Audio, Document: msg.Document, Caption: msg.Caption, CaptionEntities: msg.CaptionEntities, CaptionAbove: msg.CaptionAbove, Spoiler: msg.Spoiler}
	task.PendingChatID, task.PendingMessageID = chat, msg.ID
	until := time.Now().UTC().Add(48 * time.Hour)
	task.PendingUntil = &until
	copyRecord := map[string]any{"pending_source_id": 0, "pending_chat_id": chat, "pending_message_id": msg.ID, "pending_until": until}
	err := fileTransaction(s.db.WithContext(work), func(tx *gorm.DB) error {
		if err := mutationResult(importLease(tx, task).Updates(copyRecord)); err != nil {
			return err
		}
		if media.item().FileID == "" {
			return nil
		}
		body, err := json.Marshal(media)
		if err != nil {
			return errStorage
		}
		return fileResult(tx.Create(&model.TgImportItem{OwnerID: task.OwnerID, BotRecordID: task.BotRecordID, TaskID: task.ID, Position: position, Media: string(body)}).Error)
	})
	if cleanErr := s.clearImportCopy(work, task, token, false); cleanErr != nil {
		// 保存媒体失败也要尽可能留下清理责任。若租约已丢失，不能覆盖接手者的记录。
		if err != nil {
			importLease(s.db.WithContext(work), task).Where("pending_message_id = 0").Updates(copyRecord)
		}
		return empty, cleanErr
	}
	if err != nil {
		// 媒体断点回滚，但副本已删除，可以安全地重试原件。
		importLease(s.db.WithContext(work), task).Where("pending_source_id = ?", source).UpdateColumn("pending_source_id", 0)
	}
	return media, err
}

func (s *TgBotService) clearImportCopy(ctx context.Context, task model.TgImportTask, token string, recovering bool) error {
	if task.PendingMessageID <= 0 || task.PendingChatID == "" || task.PendingUntil == nil || !time.Now().Before(*task.PendingUntil) {
		return errImportCleanup
	}
	method := "deleteMessage"
	params := map[string]any{"chat_id": task.PendingChatID, "message_id": task.PendingMessageID}
	if recovering {
		// 删除已生效但回执或数据库更新丢失时，批量接口会跳过已不存在的消息。
		method = "deleteMessages"
		params = map[string]any{"chat_id": task.PendingChatID, "message_ids": []int64{task.PendingMessageID}}
	}
	ok, code, retry := fileCall[bool](ctx, s.client, token, method, params)
	if code == http.StatusTooManyRequests {
		return telegramRateLimit(retry)
	}
	if code != http.StatusOK || !ok {
		return errImportCleanup
	}
	q := importLease(s.db.WithContext(ctx), task).Where("pending_message_id = ? AND pending_chat_id = ?", task.PendingMessageID, task.PendingChatID).
		Updates(map[string]any{"pending_chat_id": "", "pending_message_id": 0, "pending_until": nil})
	// 首次删除时，保存媒体的事务也可能已经回滚，此时由调用方返回原始存储错误。
	if !recovering && q.RowsAffected == 0 {
		return fileResult(q.Error)
	}
	return mutationResult(q)
}
