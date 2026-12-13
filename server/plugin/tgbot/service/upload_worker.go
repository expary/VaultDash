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
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 每次只处理一个文件，不占用 getUpdates 或领取任务的工作协程。
func (s *TgBotService) RunUploadTasks(ctx context.Context) {
	for ctx.Err() == nil {
		s.processUploadTask(ctx)
		if !waitFile(ctx, time.Second) {
			return
		}
	}
}
func (s *TgBotService) processUploadTask(ctx context.Context) {
	db := s.db.WithContext(ctx)
	now := time.Now().UTC()
	var task model.TgUploadTask
	if db.Where("status IN ? AND next_at <= ?", []string{"queued", "sending"}, now).Order("next_at,id").Limit(1).Find(&task).Error != nil || task.ID == 0 {
		return
	}
	lease := randomFileCode()
	if db.Model(&task).Where("status = ? AND next_at <= ? AND lease = ?", task.Status, now, task.Lease).Updates(map[string]any{"status": "sending", "next_at": now.Add(2 * time.Minute), "lease": lease}).RowsAffected != 1 {
		return
	}
	task.Lease = lease
	// 租约定时续期。若在 Telegram 返回消息之前失去租约，需核对仓库才能再次发送。
	work, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	defer func() { stop(); <-done }()
	go func() {
		defer close(done)
		for waitFile(work, 30*time.Second) {
			if uploadLease(s.db.WithContext(work), task).UpdateColumn("next_at", time.Now().UTC().Add(2*time.Minute)).RowsAffected != 1 {
				stop()
				return
			}
		}
	}()
	saveState := func(status, msg string, delay int) {
		uploadLease(s.db, task).Updates(map[string]any{"status": status, "last_error": msg, "lease": "", "next_at": time.Now().UTC().Add(time.Duration(delay) * time.Second), "pending_receipt": status == "uncertain"})
	}
	uncertain := func() {
		saveState("uncertain", "Telegram 回执未确认，请核对仓库后再决定是否重试", 0)
	}
	if task.PendingReceipt {
		uncertain()
		return
	}
	actor := UploadActor{OwnerID: task.OwnerID, KeyID: task.KeyID, WarehouseID: task.WarehouseID}
	w, bot, cfg, err := s.uploadTarget(work, actor, task.WarehouseID)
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
	workCtx := botContext(work, bot.APIMode)
	token := string(raw)
	if task.SentFiles < task.FileCount {
		var file model.TgUploadFile
		if db.Where("task_id = ? AND owner_id = ? AND position = ?", task.ID, task.OwnerID, task.SentFiles+1).Take(&file).Error != nil || file.MessageID != 0 || file.FileSize > uploadLimit(bot.APIMode) {
			saveState("failed", errUploadFile.Error(), 0)
			return
		}
		src, err := s.openUpload(task, &file)
		if err != nil {
			saveState("failed", err.Error(), 0)
			return
		}
		defer src.Close()
		if err = s.checkIntakeTarget(workCtx, bot, token, w); err != nil {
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
		message, code, delay := s.sendUploadDocument(workCtx, token, w.ChatID, file, src)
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
	if err = s.finishUpload(db, task, w, cfg); err != nil {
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

// 原文件通过已打开的文件描述符发送。只在内存中构造 multipart 头尾，两种模式均无需暴露服务器文件路径。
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, botEndpoint(ctx)+"/bot"+token+"/sendDocument", stream)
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
func (s *TgBotService) finishUpload(db *gorm.DB, t model.TgUploadTask, w model.TgWarehouse, cfg model.TgFileConfig) error {
	return fileTransaction(db, func(tx *gorm.DB) error {
		var warehouse model.TgWarehouse
		if tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND owner_id = ? AND enabled = ? AND bot_record_id = ?", w.ID, t.OwnerID, true, t.BotRecordID).Take(&warehouse).Error != nil {
			return errUploadAccess
		}
		if tx.Where("owner_id = ? AND bot_record_id = ? AND enabled = ?", t.OwnerID, t.BotRecordID, true).Take(&cfg).Error != nil {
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
			var err error
			share, err = createDefaultShare(tx, cfg, r.ID)
			if err != nil {
				return err
			}
		}
		return mutationResult(uploadLease(tx, t).Updates(map[string]any{"status": "success", "lease": "", "resource_id": r.ID, "share_id": share.ID, "last_error": ""}))
	})
}
