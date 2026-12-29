package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	res "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const MaxUploadChunk = 16 << 20

var (
	errUploadState = errors.New("任务状态已变化，请刷新后重试")
	errUploadFile  = errors.New("文件不可用，请检查名称、大小和导入目录")
	errUploadDisk  = errors.New("暂存文件失败，请检查磁盘空间和目录权限")
	requestPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)
)

type uploadStorage struct {
	dir, imports string
	locks        [64]sync.Mutex
}

func newUploadStorage(key string) *uploadStorage {
	return &uploadStorage{dir: filepath.Join(filepath.Dir(key), "upload-staging"), imports: os.Getenv("VAULTDASH_TG_IMPORT_DIR")}
}
func (u *uploadStorage) lock(id uint) func() {
	m := &u.locks[id%uint(len(u.locks))]
	m.Lock()
	return m.Unlock
}
func (u *uploadStorage) taskDir(id uint) string { return filepath.Join(u.dir, fmt.Sprint(id)) }
func (u *uploadStorage) staged(f model.TgUploadFile) string {
	return filepath.Join(u.taskDir(f.TaskID), fmt.Sprintf("%d.part", f.Position))
}
func (u *uploadStorage) openImport(owner, warehouse uint, path string) (*os.File, error) {
	if !filepath.IsAbs(u.imports) || !filepath.IsLocal(path) || filepath.Clean(path) != path || strings.ContainsAny(path, "\\\r\n\x00") {
		return nil, errUploadFile
	}
	root, err := os.OpenRoot(u.imports)
	if err != nil {
		return nil, errUploadFile
	}
	defer root.Close()
	dir, err := root.OpenRoot(filepath.Join(fmt.Sprint(owner), fmt.Sprint(warehouse)))
	if err != nil {
		return nil, errUploadFile
	}
	defer dir.Close()
	fi, err := dir.Stat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return nil, errUploadFile
	}
	file, err := dir.Open(path)
	if err != nil {
		return nil, errUploadFile
	}
	return file, nil
}
func validDocumentName(name string) bool {
	return strings.TrimSpace(name) != "" && len(name) <= 255 && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00\r\n") && !tokenInText.MatchString(name)
}
func (s *TgBotService) uploadTarget(ctx context.Context, a UploadActor, warehouse uint, autoShare bool) (w model.TgWarehouse, b model.TgBot, err error) {
	db := s.db.WithContext(ctx)
	if !a.valid(db, warehouse) || db.Where("id = ? AND owner_id = ? AND enabled = ?", warehouse, a.OwnerID, true).Take(&w).Error != nil {
		err = errUploadAccess
		return
	}
	b, err = s.findBot(ctx, a.OwnerID, w.BotRecordID)
	// 只入库时不接管消息。自动分享需要本系统能接收领取请求。
	if err != nil || !autoShare {
		return
	}
	cfg, err := s.GetTgFileConfig(ctx, a.OwnerID, b.ID)
	if err != nil {
		return
	}
	if !cfg.Enabled || !validUsername.MatchString(b.Username) {
		err = errors.New("自动分享需要启用文件接收并同步 Bot 用户名。如只需上传，请关闭自动分享")
	}
	return
}
func (s *TgBotService) CreateTgUploadTask(ctx context.Context, a UploadActor, in request.TgUploadReq) (res.TgUploadInfo, error) {
	var empty res.TgUploadInfo
	if (len(in.Files) == 0) == (len(in.Items) == 0) || len(in.Files)+len(in.Items) > 1000 {
		return empty, errors.New("请选择文件或填写导入路径，一次最多 1000 个文件")
	}
	if in.RequestID == "" {
		in.RequestID = randomFileCode()
	}
	if !requestPattern.MatchString(in.RequestID) {
		return empty, errors.New("请求编号只能包含英文、数字、下划线或短横线")
	}
	if in.TargetIDs != nil && (len(in.TargetIDs) == 0 || len(in.TargetIDs) > 100) {
		return empty, errors.New("请指定 1 至 100 个发布目标，按分类匹配时请省略 targetIds")
	}
	autoShare := in.AutoShare == nil || *in.AutoShare
	w, b, err := s.uploadTarget(ctx, a, in.WarehouseID, autoShare)
	if err != nil {
		return empty, err
	}
	body, _ := json.Marshal(in)
	digest := fmt.Sprintf("%x", sha256.Sum256(body))
	db := s.db.WithContext(ctx)
	var old model.TgUploadTask
	lookup := func() (bool, error) {
		r := db.Where("owner_id = ? AND key_id = ? AND request_id = ?", a.OwnerID, a.KeyID, in.RequestID).Limit(1).Find(&old)
		if r.Error != nil {
			return false, errStorage
		}
		if r.RowsAffected == 0 {
			return false, nil
		}
		if old.Manifest != digest {
			return false, errors.New("请求编号已用于另一份文件清单")
		}
		return true, nil
	}
	if found, e := lookup(); e != nil {
		return empty, e
	} else if found {
		return s.GetTgUploadTask(ctx, a, old.ID)
	}
	task := model.TgUploadTask{OwnerID: a.OwnerID, BotRecordID: b.ID, WarehouseID: w.ID, KeyID: a.KeyID, RequestID: in.RequestID, Manifest: digest, Title: strings.TrimSpace(in.Title), Source: "chunk", Status: "receiving", FileCount: len(in.Files) + len(in.Items), AutoShare: autoShare, NextAt: time.Now().UTC()}
	if in.ScheduledAt != nil {
		if !in.AutoPublish || !in.ScheduledAt.After(time.Now()) {
			return empty, errors.New("定时发布需要开启自动发布并选择未来时间")
		}
		at := in.ScheduledAt.UTC()
		task.ScheduledAt = &at
	}
	if in.AutoPublish && len(in.Categories) == 0 && len(in.TargetIDs) == 0 {
		return empty, errors.New("自动发布需要明确指定分类或发布目标")
	}
	if in.MainPhotoCount < 0 || in.MainPhotoCount > 10 || tokenInText.MatchString(in.Caption) || len(utf16.Encode([]rune(in.Caption))) > 1024 {
		return empty, errors.New("请检查主帖图片数量和文案")
	}
	if in.TargetIDs != nil {
		var n int64
		if err := publishScope(db.Model(&model.TgPublishTarget{}), a.OwnerID, b.ID).Where("id IN ? AND enabled = ?", in.TargetIDs, true).Count(&n).Error; err != nil {
			return empty, errStorage
		}
		if int(n) != len(in.TargetIDs) {
			return empty, errors.New("请指定同一个 Bot 下已启用且不重复的发布目标编号")
		}
	}
	task.PublishTargetIDs, task.MainPhotoCount, task.PublishCaption, task.AutoPublish = in.TargetIDs, in.MainPhotoCount, strings.TrimSpace(in.Caption), in.AutoPublish
	if len(in.Categories) > 0 {
		cats, err := publishCategories(db, a.OwnerID, []uint{b.ID})
		if err != nil {
			return empty, err
		}
		task.PublishCategoryIDs = publishTags(cats[b.ID], "", "", in.Categories)
		if len(task.PublishCategoryIDs) != len(in.Categories) {
			return empty, errors.New("请检查分类是否重复或未在该 Bot 中创建")
		}
	}
	if len(in.Files) > 0 {
		task.Source = "local"
		task.Status = "queued"
	}
	files := make([]model.TgUploadFile, task.FileCount)
	for i := range files {
		f := &files[i]
		f.OwnerID, f.BotRecordID, f.Position = a.OwnerID, b.ID, i+1
		if task.Source == "local" {
			f.Path = in.Files[i]
			f.FileName = filepath.Base(f.Path)
			file, e := s.uploads.openImport(a.OwnerID, w.ID, f.Path)
			if e != nil {
				return empty, e
			}
			info, e := file.Stat()
			file.Close()
			if e != nil || !info.Mode().IsRegular() {
				return empty, errUploadFile
			}
			f.FileSize = info.Size()
			f.Received = f.FileSize
		} else {
			item := in.Items[i]
			f.FileName, f.FileSize, f.SHA256 = item.FileName, item.FileSize, strings.ToLower(item.SHA256)
			if decoded, e := hex.DecodeString(f.SHA256); e != nil || len(decoded) != sha256.Size {
				return empty, errors.New("请提交每个文件的 SHA-256 校验值")
			}
		}
		if !validDocumentName(f.FileName) || f.FileSize < 1 {
			return empty, errUploadFile
		}
		if f.FileSize > maxUploadFileSize {
			return empty, fmt.Errorf("本地服务单文件上限为 %d MB，请检查第 %d 个文件", maxUploadFileSize>>20, i+1)
		}
		task.TotalSize += f.FileSize
		task.Received += f.Received
	}
	if task.Title == "" {
		task.Title = fileShort(files[0].FileName, 128)
	}
	if tokenInText.MatchString(task.Title) || len([]rune(task.Title)) > 128 {
		return empty, errors.New("请检查合集标题")
	}
	err = fileTransaction(db, func(tx *gorm.DB) error {
		var bot model.TgBot
		if tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ? AND owner_id = ?", b.ID, a.OwnerID).Take(&bot).Error != nil {
			return errUploadState
		}
		var warehouse model.TgWarehouse
		if tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND owner_id = ? AND bot_record_id = ? AND enabled = ?", w.ID, a.OwnerID, b.ID, true).Take(&warehouse).Error != nil || !a.valid(tx, w.ID) {
			return errUploadAccess
		}
		if tx.Create(&task).Error != nil {
			return errStorage
		}
		for i := range files {
			files[i].TaskID = task.ID
		}
		return fileResult(tx.CreateInBatches(files, 50).Error)
	})
	if err != nil {
		if found, _ := lookup(); found {
			return s.GetTgUploadTask(ctx, a, old.ID)
		}
		return empty, err
	}
	return s.GetTgUploadTask(ctx, a, task.ID)
}

// 分享码仍可用于管理员追加。仅在仓库、合集和原分享仍允许发放时提供领取链接。
const uploadFields = `telegram_upload_tasks.*, w.name AS warehouse_name, s.code AS share_code,
 CASE WHEN r.id IS NOT NULL THEN b.username ELSE '' END AS username`

func uploadJoin(q *gorm.DB) *gorm.DB {
	return q.Joins("LEFT JOIN telegram_warehouses w ON w.id = telegram_upload_tasks.warehouse_id AND w.owner_id = telegram_upload_tasks.owner_id").
		Joins("JOIN telegram_bots b ON b.id = telegram_upload_tasks.bot_record_id AND b.owner_id = telegram_upload_tasks.owner_id").
		Joins(`LEFT JOIN telegram_shares s ON s.id = telegram_upload_tasks.share_id AND s.owner_id = b.owner_id
			AND s.bot_record_id = b.id AND s.resource_id = telegram_upload_tasks.resource_id AND s.enabled = ?`, true).
		Joins(`LEFT JOIN telegram_resources r ON r.id = s.resource_id AND r.owner_id = b.owner_id AND r.bot_record_id = b.id
			AND r.warehouse_id = w.id AND w.enabled = ? AND r.status = 'ready'
			AND (s.expires_at IS NULL OR s.expires_at > ?) AND (s.max_claims = 0 OR s.claims < s.max_claims)`, true, time.Now().UTC())
}

func (s *TgBotService) GetTgUploadTask(ctx context.Context, a UploadActor, id uint) (res.TgUploadInfo, error) {
	var row res.TgUploadInfo
	db := s.db.WithContext(ctx)
	if uploadJoin(a.tasks(db)).Select(uploadFields).Where("telegram_upload_tasks.id = ?", id).Take(&row).Error != nil || !a.valid(db, row.WarehouseID) {
		return res.TgUploadInfo{}, errUploadAccess
	}
	if db.Where("task_id = ? AND owner_id = ?", id, a.OwnerID).Order("position").Find(&row.Files).Error != nil {
		return row, errStorage
	}
	row.ShareURL = shareURL(row.Username, row.ShareIDCode)
	return row, nil
}
func (s *TgBotService) GetTgUploadTaskList(ctx context.Context, owner uint, q request.TgFileSearch) ([]res.TgUploadInfo, int64, error) {
	db := uploadJoin(fileQuery(s.db.WithContext(ctx), "telegram_upload_tasks", owner, q, "telegram_upload_tasks.title", "w.name", "telegram_upload_tasks.request_id"))
	if q.Status != "" {
		db = db.Where("telegram_upload_tasks.status = ?", q.Status)
	}
	if q.WarehouseID != 0 {
		db = db.Where("telegram_upload_tasks.warehouse_id = ?", q.WarehouseID)
	}
	rows, total, err := filePage[res.TgUploadInfo](db, uploadFields, "telegram_upload_tasks.id DESC", q)
	for i := range rows {
		rows[i].ShareURL = shareURL(rows[i].Username, rows[i].ShareIDCode)
	}
	return rows, total, err
}

// 只顺序追加。写入并同步文件后才推进数据库偏移，重启后从最后确认字节恢复。
func (s *TgBotService) UploadTgFileChunk(ctx context.Context, a UploadActor, in request.TgUploadChunkReq, body io.Reader) (int64, error) {
	if in.Offset < 0 || in.Position < 1 {
		return 0, errUploadFile
	}
	chunk, err := io.ReadAll(io.LimitReader(body, MaxUploadChunk+1))
	if err != nil || len(chunk) == 0 || len(chunk) > MaxUploadChunk {
		return 0, errors.New("请发送 1 字节至 16 MB 的二进制分片")
	}
	defer s.uploads.lock(in.ID)()
	db := s.db.WithContext(ctx)
	var task model.TgUploadTask
	var f model.TgUploadFile
	if a.tasks(db).Where("id = ? AND status = ? AND source = ?", in.ID, "receiving", "chunk").Take(&task).Error != nil || !a.valid(db, task.WarehouseID) {
		return 0, errUploadState
	}
	if db.Where("task_id = ? AND position = ? AND owner_id = ?", in.ID, in.Position, a.OwnerID).Take(&f).Error != nil {
		return 0, errUploadFile
	}
	n := int64(len(chunk))
	if in.Offset > f.Received || in.Offset > f.FileSize-n {
		return f.Received, errors.New("分片位置或大小不符，请查询任务进度后续传")
	}
	if os.MkdirAll(s.uploads.taskDir(task.ID), 0700) != nil {
		return 0, errUploadDisk
	}
	out, err := os.OpenFile(s.uploads.staged(f), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return 0, errUploadDisk
	}
	defer out.Close()
	if in.Offset < f.Received {
		if in.Offset+n > f.Received {
			return f.Received, errUploadState
		}
		check := sha256.New()
		if _, err = io.CopyN(check, io.NewSectionReader(out, in.Offset, n), n); err != nil || hex.EncodeToString(check.Sum(nil)) != fmt.Sprintf("%x", sha256.Sum256(chunk)) {
			return f.Received, errors.New("重复分片与已收到的数据不一致")
		}
		return f.Received, nil
	}
	if _, err = out.WriteAt(chunk, in.Offset); err != nil || out.Truncate(in.Offset+n) != nil || out.Sync() != nil {
		return f.Received, errUploadDisk
	}
	err = fileTransaction(db, func(tx *gorm.DB) error {
		if tx.Model(&f).Where("received = ?", in.Offset).Update("received", in.Offset+n).RowsAffected != 1 {
			return errUploadState
		}
		return mutationResult(tx.Model(&task).Where("status = ?", "receiving").Update("received", gorm.Expr("received + ?", n)))
	})
	if err != nil {
		return in.Offset, err
	}
	return in.Offset + n, nil
}
func (s *TgBotService) ChangeTgUploadTask(ctx context.Context, a UploadActor, in request.TgUploadAction, action string) error {
	defer s.uploads.lock(in.ID)()
	db := s.db.WithContext(ctx)
	var task model.TgUploadTask
	if a.tasks(db).Where("id = ?", in.ID).Take(&task).Error != nil || !a.valid(db, task.WarehouseID) {
		return errUploadAccess
	}
	values := map[string]any{"status": "queued", "last_error": "", "pending_receipt": false, "next_at": time.Now().UTC(), "lease": ""}
	switch action {
	case "complete":
		if task.Status == "success" || task.Status == "queued" || task.Status == "sending" {
			return nil
		}
		if task.Status != "receiving" || task.Received != task.TotalSize {
			return errors.New("尚有文件未传完，请从已确认的位置继续上传")
		}
	case "retry":
		if task.Status != "failed" && task.Status != "uncertain" {
			return errUploadState
		}
		if task.Status == "uncertain" && !in.Confirm {
			return errors.New("请先核对仓库，确认后才能重试可能重复的文件")
		}
	case "cancel":
		if task.Status == "sending" || task.Status == "success" {
			return errUploadState
		}
		values["status"] = "cancelled"
	default:
		return errUploadState
	}
	if action != "cancel" {
		if _, _, err := s.uploadTarget(ctx, a, task.WarehouseID, task.AutoShare); err != nil {
			return err
		}
	}
	if db.Model(&task).Where("status = ? AND updated_at = ?", task.Status, task.UpdatedAt).Updates(values).RowsAffected != 1 {
		return errUploadState
	}
	if action == "cancel" {
		return fileResult(os.RemoveAll(s.uploads.taskDir(in.ID)))
	}
	return nil
}
