package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 每个 Bot 一次只发送一个文件。限制并行的 Bot 数量，避免大量任务同时读盘。
const maxUploadWorkers = 4

func (s *TgBotService) RunUploadTasks(ctx context.Context) {
	var workers sync.WaitGroup
	defer workers.Wait()
	// 清理已核验的临时转发不占上传名额，也不要求启用收件轮询。
	workers.Go(func() {
		for waitFile(ctx, 10*time.Second) {
			s.cleanupImportCopy(ctx)
		}
	})
	slots := make(chan struct{}, maxUploadWorkers)
	for ctx.Err() == nil {
		for _, task := range s.pendingUploads(ctx, cap(slots)-len(slots)) {
			if !s.claimUpload(ctx, &task) {
				continue
			}
			slots <- struct{}{}
			workers.Go(func() {
				defer func() { <-slots }()
				s.processUploadTask(ctx, task)
			})
		}
		if !waitFile(ctx, time.Second) {
			return
		}
	}
}

func readyUploadBots(db *gorm.DB, now time.Time) *gorm.DB {
	return db.Model(&model.TgBot{}).Select("id").Where("(upload_retry_at IS NULL OR upload_retry_at <= ?)", now)
}

// 同一 Bot 优先处理发送中的任务。限制候选数量前先排除限流中的 Bot，以免占用其他 Bot 的名额。
func (s *TgBotService) pendingUploads(ctx context.Context, limit int) []model.TgUploadTask {
	if limit <= 0 {
		return nil
	}
	db := s.db.WithContext(ctx)
	now := time.Now().UTC()
	ready := readyUploadBots(db, now).Where("id = telegram_upload_tasks.bot_record_id AND owner_id = telegram_upload_tasks.owner_id")
	heads := db.Model(&model.TgUploadTask{}).
		Select("COALESCE(MIN(CASE WHEN status = 'sending' THEN id END), MIN(id))").
		Where("status IN ?", []string{"queued", "sending"}).Group("bot_record_id")
	var tasks []model.TgUploadTask
	if db.Where("id IN (?) AND next_at <= ? AND EXISTS (?)", heads, now, ready).Order("next_at,id").Limit(limit).Find(&tasks).Error != nil {
		return nil
	}
	return tasks
}

// 多个调度进程可能读到同一个快照。锁住 Bot 再复核队首和租约，不持锁进行文件或网络操作。
func (s *TgBotService) claimUpload(ctx context.Context, task *model.TgUploadTask) bool {
	lease := randomFileCode()
	err := fileTransaction(s.db.WithContext(ctx), func(tx *gorm.DB) error {
		var bot model.TgBot
		if readyUploadBots(tx, time.Now().UTC()).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ?", task.BotRecordID, task.OwnerID).Take(&bot).Error != nil {
			return errStorage
		}
		var head model.TgUploadTask
		if tx.Where("bot_record_id = ? AND status IN ?", bot.ID, []string{"queued", "sending"}).
			Order("CASE WHEN status = 'sending' THEN 0 ELSE 1 END, id").Take(&head).Error != nil || head.ID != task.ID {
			return errUploadState
		}
		now := time.Now().UTC()
		if tx.Model(&head).Where("status = ? AND next_at <= ? AND lease = ?", head.Status, now, head.Lease).
			Updates(map[string]any{"status": "sending", "next_at": now.Add(2 * time.Minute), "lease": lease}).RowsAffected != 1 {
			return errUploadState
		}
		*task = head
		return nil
	})
	return err == nil
}

func (s *TgBotService) processUploadTask(ctx context.Context, task model.TgUploadTask) {
	db := s.db.WithContext(ctx)
	// 租约定时续期。若在 Telegram 返回消息之前失去租约，需核对仓库才能再次发送。
	work, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	defer func() { stop(); <-done }()
	go func(leased model.TgUploadTask) {
		defer close(done)
		for waitFile(work, 30*time.Second) {
			if uploadLease(s.db.WithContext(work), leased).UpdateColumn("next_at", time.Now().UTC().Add(2*time.Minute)).RowsAffected != 1 {
				stop()
				return
			}
		}
	}(task)
	saveState := func(status, msg string, delay int) {
		next := time.Now().UTC().Add(time.Duration(delay) * time.Second)
		err := fileTransaction(s.db, func(tx *gorm.DB) error {
			// 429 的等待时间属于整个 Bot。与释放租约一起提交，不能缩短已有的等待时间。
			if delay > 0 {
				if err := tx.Model(&model.TgBot{}).Where("id = ? AND owner_id = ?", task.BotRecordID, task.OwnerID).
					Where("(upload_retry_at IS NULL OR upload_retry_at < ?)", next).UpdateColumn("upload_retry_at", next).Error; err != nil {
					return errStorage
				}
			}
			return mutationResult(uploadLease(tx, task).Updates(map[string]any{
				"status": status, "last_error": msg, "lease": "", "next_at": next, "pending_receipt": status == "uncertain",
			}))
		})
		if err != nil && delay > 0 {
			// Bot 表写入失败时，让原任务保持 sending 占住队首直到限流结束。
			// 清掉租约以停止续期，明确的 429 不应在恢复时被当成回执不明。
			uploadLease(s.db, task).Updates(map[string]any{
				"last_error": msg, "lease": "", "next_at": next, "pending_receipt": false,
			})
		}
	}
	uncertain := func() {
		saveState("uncertain", "Telegram 回执未确认，请核对仓库后再决定是否重试", 0)
	}
	if task.PendingReceipt {
		uncertain()
		return
	}
	actor := UploadActor{OwnerID: task.OwnerID, KeyID: task.KeyID, WarehouseID: task.WarehouseID}
	w, bot, err := s.uploadTarget(work, actor, task.WarehouseID, task.AutoShare)
	if err != nil {
		saveState("failed", err.Error(), 0)
		return
	}
	if bot.ID != task.BotRecordID {
		saveState("failed", errUploadAccess.Error(), 0)
		return
	}
	id, raw, err := s.openToken(bot.SealedToken)
	defer clear(raw)
	if err != nil || id != bot.BotID {
		saveState("failed", errToken.Error(), 0)
		return
	}
	token := string(raw)
	if task.SentFiles < task.FileCount {
		var file model.TgUploadFile
		if db.Where("task_id = ? AND owner_id = ? AND position = ?", task.ID, task.OwnerID, task.SentFiles+1).Take(&file).Error != nil || file.MessageID != 0 || file.FileSize > maxUploadFileSize {
			saveState("failed", errUploadFile.Error(), 0)
			return
		}
		src, err := s.openUpload(task, &file)
		if err != nil {
			saveState("failed", err.Error(), 0)
			return
		}
		defer src.Close()
		if err = s.checkIntakeTarget(work, bot, token, w); err != nil {
			var retry telegramRateLimit
			if errors.As(err, &retry) {
				saveState("queued", "Telegram 限流，稍后自动继续", max(1, int(retry)))
				return
			}
			saveState("failed", err.Error(), 0)
			return
		}
		if !actor.valid(db, w.ID) {
			saveState("failed", errUploadAccess.Error(), 0)
			return
		}
		if uploadLease(db, task).UpdateColumn("pending_receipt", true).RowsAffected != 1 {
			return
		}
		message, code, delay := s.sendUploadDocument(work, token, w.ChatID, file, src)
		if code == 429 {
			saveState("queued", "Telegram 限流，稍后自动继续", max(1, delay))
			return
		}
		if code >= 400 && code < 500 {
			saveState("failed", "Telegram 拒绝文件，请核验仓库权限或文件大小后重试", 0)
			return
		}
		if code != http.StatusOK || message.ID <= 0 || strconv.FormatInt(message.Chat.ID, 10) != w.ChatID || message.Document == nil || message.Document.ID == "" || message.Document.Size != file.FileSize {
			uncertain()
			return
		}
		doc := message.Document
		err = fileTransaction(db, func(tx *gorm.DB) error {
			if tx.Model(&file).Where("message_id = 0").Updates(map[string]any{"message_id": message.ID, "file_id": doc.ID, "file_unique_id": doc.Unique, "mime_type": doc.Mime, "sha256": file.SHA256}).RowsAffected != 1 {
				return errStorage
			}
			return mutationResult(uploadLease(tx, task).Updates(map[string]any{"sent_files": task.SentFiles + 1, "pending_receipt": false, "last_error": ""}))
		})
		if err != nil {
			uncertain()
			return
		}
		task.SentFiles++
		if task.SentFiles < task.FileCount {
			saveState("queued", "", 0)
			return
		}
	}
	if err = s.finishUpload(db, task, w); err != nil {
		saveState("failed", err.Error(), 0)
		return
	}
	_ = os.RemoveAll(s.uploads.taskDir(task.ID))
}
func uploadLease(db *gorm.DB, t model.TgUploadTask) *gorm.DB {
	return db.Model(&model.TgUploadTask{}).Where("id = ? AND status = ? AND lease = ?", t.ID, "sending", t.Lease)
}
func (s *TgBotService) openUpload(task model.TgUploadTask, f *model.TgUploadFile) (*os.File, error) {
	var src *os.File
	var err error
	if task.Source == "local" {
		src, err = s.uploads.openImport(task.OwnerID, task.WarehouseID, f.Path)
	} else {
		src, err = os.Open(s.uploads.staged(*f))
	}
	if err != nil {
		return nil, errUploadFile
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(src, f.FileSize+1))
	digest := hex.EncodeToString(h.Sum(nil))
	if err != nil || n != f.FileSize || f.SHA256 != "" && digest != f.SHA256 {
		src.Close()
		return nil, errors.New("文件大小或 SHA-256 校验失败，请取消任务并重新上传")
	}
	if _, err = src.Seek(0, io.SeekStart); err != nil {
		src.Close()
		return nil, errUploadFile
	}
	f.SHA256 = digest
	return src, nil
}

// 原文件通过已打开的文件描述符发送。只在内存中构造 multipart 头尾，无需暴露服务器文件路径。
func (s *TgBotService) sendUploadDocument(ctx context.Context, token, chat string, f model.TgUploadFile, src io.Reader) (fileMessage, int, int) {
	var buf bytes.Buffer
	m := multipart.NewWriter(&buf)
	if m.WriteField("chat_id", chat) != nil || m.WriteField("disable_content_type_detection", "true") != nil {
		return fileMessage{}, 400, 0
	}
	if _, err := m.CreateFormFile("document", f.FileName); err != nil {
		return fileMessage{}, 400, 0
	}
	idx := buf.Len()
	if m.Close() != nil {
		return fileMessage{}, 400, 0
	}
	stream := io.MultiReader(bytes.NewReader(buf.Bytes()[:idx]), io.LimitReader(src, f.FileSize), bytes.NewReader(buf.Bytes()[idx:]))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, localBotEndpoint+"/bot"+token+"/sendDocument", stream)
	if err != nil {
		return fileMessage{}, 400, 0
	}
	req.ContentLength = int64(buf.Len()) + f.FileSize
	req.Header.Set("Content-Type", m.FormDataContentType())
	client := *s.client
	client.Timeout = 2 * time.Hour
	return telegramResponse[fileMessage](&client, req, "sendDocument")
}

// 整批回执齐全后一次事务生成可见资源、目录和默认分享。失败只重试本地入库。
func (s *TgBotService) finishUpload(db *gorm.DB, t model.TgUploadTask, w model.TgWarehouse) error {
	return fileTransaction(db, func(tx *gorm.DB) error {
		var warehouse model.TgWarehouse
		if tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND owner_id = ? AND enabled = ? AND bot_record_id = ?", w.ID, t.OwnerID, true, t.BotRecordID).Take(&warehouse).Error != nil {
			return errUploadAccess
		}
		var files []model.TgUploadFile
		if tx.Where("owner_id = ? AND task_id = ?", t.OwnerID, t.ID).Order("position").Find(&files).Error != nil || len(files) != t.FileCount {
			return errStorage
		}
		r := model.TgResource{OwnerID: t.OwnerID, BotRecordID: t.BotRecordID, WarehouseID: w.ID, Title: t.Title, Status: "ready", FileCount: t.FileCount, TotalSize: t.TotalSize}
		if tx.Create(&r).Error != nil {
			return errStorage
		}
		items := make([]model.TgResourceItem, len(files))
		for i, f := range files {
			if f.Position != i+1 || f.MessageID <= 0 || f.FileID == "" {
				return errStorage
			}
			items[i] = model.TgResourceItem{OwnerID: t.OwnerID, BotRecordID: t.BotRecordID, ResourceID: r.ID, Position: f.Position, SourceChatID: w.ChatID, ChatID: w.ChatID, SourceMessageID: f.MessageID, MessageID: f.MessageID, Kind: "document", FileName: f.FileName, FileSize: f.FileSize, FileID: f.FileID, FileUniqueID: f.FileUniqueID, MimeType: f.MimeType}
		}
		if tx.CreateInBatches(items, 35).Error != nil {
			return errStorage
		}
		var share model.TgShare
		if t.AutoShare {
			var cfg model.TgFileConfig
			if tx.Where("owner_id = ? AND bot_record_id = ? AND enabled = ?", t.OwnerID, t.BotRecordID, true).Take(&cfg).Error != nil {
				return errUploadAccess
			}
			var err error
			share, err = createDefaultShare(tx, cfg, r.ID)
			if err != nil {
				return err
			}
		}
		if len(t.PublishCategoryIDs) > 0 || len(t.PublishTargetIDs) > 0 || t.MainPhotoCount > 0 || t.PublishCaption != "" {
			options := publishUploadOptions{TargetIDs: t.PublishTargetIDs, MainPhotoCount: t.MainPhotoCount, Caption: t.PublishCaption}
			if err := prepareUploadPublish(tx, r, t.PublishCategoryIDs, t.AutoPublish, t.ScheduledAt, options); err != nil {
				return err
			}
		}
		return mutationResult(uploadLease(tx, t).Updates(map[string]any{"status": "success", "lease": "", "resource_id": r.ID, "share_id": share.ID, "last_error": ""}))
	})
}
