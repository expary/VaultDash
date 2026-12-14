package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	res "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type publishPlan struct {
	preview   res.TgPublishPreview
	resource  model.TgResource
	saved     model.TgPublishSelection
	share     model.TgShare
	url       string
	receiver  bool
	warehouse bool
}

func publishFileLimit(kind string) int64 {
	if kind == "photo" {
		return 10 << 20
	}
	return maxUploadFileSize
}

// 原生媒体复用 file_id。文档需要重新上传，编排时先排除已知超过上限的文件。
func publishKind(item model.TgResourceItem) string {
	if item.FileID == "" {
		return ""
	}
	switch item.Kind {
	case "video", "photo":
		return item.Kind
	case "document":
		ext, mime := strings.ToLower(filepath.Ext(item.FileName)), strings.ToLower(item.MimeType)
		var kind string
		switch {
		case ext == ".jpg", ext == ".jpeg", ext == ".png", ext == "" && (mime == "image/jpeg" || mime == "image/png"):
			kind = "photo"
		case ext == ".mp4", ext == "" && mime == "video/mp4":
			kind = "video"
		default:
			return ""
		}
		if item.FileSize <= publishFileLimit(kind) {
			return kind
		}
	}
	return ""
}

func publishIDsValid(ids []uint, allowed map[uint]string, kind string) bool {
	seen := make(map[uint]bool, len(ids))
	for _, id := range ids {
		if seen[id] || allowed[id] != kind {
			return false
		}
		seen[id] = true
	}
	return true
}
func (p *publishPlan) loadContent(db *gorm.DB, content *request.TgPublishContent) error {
	r := p.resource
	scope := func() *gorm.DB { return publishScope(db, r.OwnerID, r.BotRecordID) }
	v := &p.preview
	if scope().Order("id").Find(&v.Categories).Error != nil || scope().Where("resource_id = ?", r.ID).Limit(1).Find(&p.saved).Error != nil {
		return errStorage
	}
	var items []model.TgResourceItem
	if scope().Select("id", "kind", "position", "file_name", "file_size", "mime_type", "file_id").Where("resource_id = ?", r.ID).Order("position, id").Find(&items).Error != nil {
		return errStorage
	}
	allowed := make(map[uint]string)
	photos, videos := []uint{}, []uint{}
	v.Media = []res.TgPublishMedia{}
	for _, item := range items {
		k := publishKind(item)
		if k == "" {
			continue
		}
		allowed[item.ID] = k
		if k == "photo" {
			if len(photos) < 10 {
				photos = append(photos, item.ID)
			}
		} else if len(videos) < 1000 {
			videos = append(videos, item.ID)
		}
		v.Media = append(v.Media, res.TgPublishMedia{ID: item.ID, Position: item.Position, Name: fileLabel(item), Kind: k, FileSize: item.FileSize})
	}
	switch {
	case content != nil:
		v.Content = *content
	case p.saved.ID != 0:
		d := p.saved
		v.Content = request.TgPublishContent{Title: d.Title, Description: d.Description, CategoryIDs: d.CategoryIDs, PhotoIDs: d.PhotoIDs, VideoIDs: d.VideoIDs}
		// 编辑合集后已经删除的选择不再有效。保留仍然存在的选择，不自动换成其他文件。
		v.Content.PhotoIDs = slices.DeleteFunc(slices.Clone(d.PhotoIDs), func(id uint) bool { return allowed[id] != "photo" })
		v.Content.VideoIDs = slices.DeleteFunc(slices.Clone(d.VideoIDs), func(id uint) bool { return allowed[id] != "video" })
	default:
		v.Content = request.TgPublishContent{Title: r.Title, Description: r.Description, CategoryIDs: publishTags(v.Categories, r.Title, r.Description, nil), PhotoIDs: photos, VideoIDs: videos}
	}
	c := &v.Content
	c.Title = strings.TrimSpace(c.Title)
	c.Description = strings.TrimSpace(c.Description)
	c.PhotoIDs = append([]uint{}, c.PhotoIDs...)
	c.VideoIDs = append([]uint{}, c.VideoIDs...)
	c.CategoryIDs = append([]uint{}, c.CategoryIDs...)
	if c.Title == "" || tokenInText.MatchString(c.Title+" "+c.Description) || len(c.PhotoIDs) > 10 || len(c.VideoIDs) > 1000 || !publishIDsValid(c.PhotoIDs, allowed, "photo") || !publishIDsValid(c.VideoIDs, allowed, "video") {
		return errors.New("请检查发布标题、描述和所选媒体，文件须属于该合集")
	}
	slices.Sort(c.CategoryIDs)
	if len(slices.Compact(slices.Clone(c.CategoryIDs))) != len(c.CategoryIDs) || len(publishNames(v.Categories, c.CategoryIDs)) != len(c.CategoryIDs) {
		return errPublishConfig
	}
	return nil
}

var errPublishStarting = errors.New("文件接收器正在恢复，稍后自动重试")

// 已启用的接收器在处理重启后的首批更新时仍处于 starting 状态。
// 允许该批次保存自动任务，但只有轮询成功且租约有效时才能实际发送。
func publishReceiverState(db *gorm.DB, owner, bot uint) error {
	var cfg model.TgFileConfig
	if publishScope(db, owner, bot).Select("enabled", "status", "lease_until").Limit(1).Find(&cfg).Error != nil {
		return errStorage
	}
	if !cfg.Enabled {
		return errPublishReceiver
	}
	if cfg.Status != "running" || cfg.LeaseUntil == nil || !cfg.LeaseUntil.After(time.Now().UTC()) {
		return errPublishStarting
	}
	return nil
}

func (p *publishPlan) loadAvailability(db *gorm.DB, automatic bool) error {
	r := p.resource
	scope := func() *gorm.DB { return publishScope(db, r.OwnerID, r.BotRecordID) }
	var n int64
	if scope().Model(&model.TgWarehouse{}).Where("id = ? AND enabled = ?", r.WarehouseID, true).Count(&n).Error != nil {
		return errStorage
	}
	p.warehouse = n > 0
	receiver := publishReceiverState(db, r.OwnerID, r.BotRecordID)
	if errors.Is(receiver, errStorage) {
		return receiver
	}
	p.receiver = receiver == nil || automatic && errors.Is(receiver, errPublishStarting)
	if scope().Where("resource_id = ? AND enabled = ? AND (expires_at IS NULL OR expires_at > ?) AND (max_claims = 0 OR claims + reserved < max_claims)", r.ID, true, time.Now().UTC()).Order("id DESC").Limit(1).Find(&p.share).Error != nil {
		return errStorage
	}
	if p.share.ID != 0 {
		var b model.TgBot
		if db.Select("username").Where("id = ? AND owner_id = ?", r.BotRecordID, r.OwnerID).Take(&b).Error != nil {
			return errStorage
		}
		p.url = shareURL(b.Username, p.share.Code)
	}
	return nil
}

func publishPlainTitle(title string, categories []model.TgPublishCategory) string {
	known := make(map[string]bool, len(categories))
	for _, c := range categories {
		known["#"+c.Name] = true
	}
	words := strings.Fields(title)
	return strings.Join(slices.DeleteFunc(words, func(word string) bool { return known[word] }), " ")
}

func (p *publishPlan) route(rule model.TgPublishRule, t model.TgPublishTarget, tpl model.TgPublishTemplate, matched []uint, used map[string]bool) res.TgPublishRoute {
	c := p.preview.Content
	r := res.TgPublishRoute{
		TargetID: t.ID, TargetTitle: t.Title, ChatID: t.ChatID,
		DiscussionID: t.DiscussionID, DiscussionTitle: t.DiscussionTitle,
		RuleID: rule.ID, Automatic: rule.Automatic, Categories: publishNames(p.preview.Categories, matched),
		TemplateID: tpl.ID, TemplateName: tpl.Name, Mode: tpl.Mode,
		Protect: tpl.Protect, IntervalSeconds: tpl.IntervalSeconds,
	}
	r.PhotoIDs = c.PhotoIDs[:min(len(c.PhotoIDs), max(tpl.PhotoCount, 0))]
	r.VideoIDs = []uint{}
	if tpl.Mode == "video" {
		r.VideoIDs = c.VideoIDs
		if tpl.VideoLimit > 0 && tpl.VideoLimit < len(c.VideoIDs) {
			r.VideoIDs = c.VideoIDs[:tpl.VideoLimit]
		}
	}
	r.Caption = strings.TrimSpace(strings.NewReplacer(
		"{标题}", c.Title, "{纯标题}", publishPlainTitle(c.Title, p.preview.Categories), "{描述}", c.Description,
		"{分类}", strings.Join(publishNames(p.preview.Categories, c.CategoryIDs), "、"),
		"{视频数}", strconv.Itoa(len(c.VideoIDs)), "{大小}", fileBytes(p.resource.TotalSize), "{链接}", p.url,
	).Replace(tpl.Body))
	switch {
	case used[t.ChatID] || used[t.DiscussionID]:
		r.Blocked = "该目标或关联讨论组已有发布任务"
	case !t.Enabled || !rule.Enabled:
		r.Blocked = "目标或订阅已停用"
	case !p.warehouse:
		r.Blocked = "文件仓库已停用"
	case t.DiscussionID != "" && !p.receiver:
		r.Blocked = errPublishReceiver.Error()
	case len(r.PhotoIDs) == 0:
		r.Blocked = "请至少选择一张预览图"
	case tpl.Mode == "video" && len(r.VideoIDs) == 0:
		r.Blocked = "请至少选择一个视频"
	case strings.Contains(tpl.Body, "{链接}") && (p.url == "" || !p.receiver):
		r.Blocked = "需要有效的分享链接和运行中的文件接收器"
	case r.Caption == "" || len(utf16.Encode([]rune(r.Caption))) > 1024 || tokenInText.MatchString(r.Caption):
		r.Blocked = "请检查文案，不能为空或超过 1024 个字符"
	}
	return r
}

func matchPublishCategories(rule model.TgPublishRule, categories []uint) []uint {
	if rule.AllCategories {
		return categories
	}
	var matched []uint
	for _, id := range rule.CategoryIDs {
		if slices.Contains(categories, id) {
			matched = append(matched, id)
		}
	}
	return matched
}

func (p *publishPlan) buildRoutes(db *gorm.DB) error {
	r := p.resource
	scope := func() *gorm.DB { return publishScope(db, r.OwnerID, r.BotRecordID) }
	var rules []model.TgPublishRule
	var targets []model.TgPublishTarget
	var templates []model.TgPublishTemplate
	var tasks []model.TgPublishTask
	if scope().Order("id").Find(&rules).Error != nil || scope().Find(&targets).Error != nil || scope().Find(&templates).Error != nil || scope().Select("chat_id", "discussion_id").Where("resource_id = ? AND dedupe_key IS NOT NULL", r.ID).Find(&tasks).Error != nil {
		return errStorage
	}
	used := make(map[string]bool)
	dest := make(map[uint]model.TgPublishTarget)
	formats := make(map[uint]model.TgPublishTemplate)
	for _, t := range tasks {
		used[t.ChatID] = true
		if t.DiscussionID != "" {
			used[t.DiscussionID] = true
		}
	}
	for _, t := range targets {
		dest[t.ID] = t
	}
	for _, t := range templates {
		formats[t.ID] = t
	}
	v := &p.preview
	v.Routes = []res.TgPublishRoute{}
	discussions := map[string]bool{}
	for _, rule := range rules {
		matched := matchPublishCategories(rule, v.Content.CategoryIDs)
		t, tpl := dest[rule.TargetID], formats[rule.TemplateID]
		if len(matched) == 0 || t.ID == 0 || tpl.ID == 0 {
			continue
		}
		route := p.route(rule, t, tpl, matched, used)
		// 先合并全部生效订阅，再按发布时机筛选。人工频道不可由自动讨论组绕过。
		if t.Enabled && rule.Enabled && route.DiscussionID != "" {
			if discussions[route.DiscussionID] {
				route.Blocked = "已有频道使用这个讨论组"
			} else {
				discussions[route.DiscussionID] = true
			}
		}
		v.Routes = append(v.Routes, route)
	}
	for i, route := range v.Routes {
		if route.Blocked == "" && discussions[route.ChatID] {
			v.Routes[i].Blocked = "优先发布到关联频道，不重复投递讨论组"
		}
	}
	return nil
}

func (p *publishPlan) prepare(db *gorm.DB, content *request.TgPublishContent) error {
	if err := p.loadContent(db, content); err != nil {
		return err
	}
	if err := p.loadAvailability(db, false); err != nil {
		return err
	}
	if err := p.buildRoutes(db); err != nil {
		return err
	}
	// 确认时用服务端查询结果重新计算。浏览器不能直接指定群号、file_id 或文案快照。
	raw, err := json.Marshal([]any{p.resource.ID, p.resource.UpdatedAt, p.saved.UpdatedAt, p.preview})
	if err != nil {
		return errStorage
	}
	p.preview.Version = fmt.Sprintf("%x", sha256.Sum256(raw))
	return nil
}
func (s *TgBotService) PreviewTgPublish(ctx context.Context, owner uint, in request.TgPublishPreviewReq) (res.TgPublishPreview, error) {
	var p publishPlan
	db := s.db.WithContext(ctx)
	if err := db.Where("id = ? AND owner_id = ? AND status = ?", in.ResourceID, owner, "ready").Take(&p.resource).Error; err != nil {
		return p.preview, fileResult(err)
	}
	err := p.prepare(db, in.Content)
	return p.preview, err
}
func (p *publishPlan) save(tx *gorm.DB) error {
	r, c := p.resource, p.preview.Content
	d := model.TgPublishSelection{
		ID: p.saved.ID, OwnerID: r.OwnerID, BotRecordID: r.BotRecordID, ResourceID: r.ID,
		CategoryIDs: c.CategoryIDs, PhotoIDs: c.PhotoIDs, VideoIDs: c.VideoIDs,
		Title: c.Title, Description: c.Description,
	}
	if d.ID == 0 {
		return fileResult(tx.Create(&d).Error)
	}
	return mutationResult(publishScope(tx.Model(&d), r.OwnerID, r.BotRecordID).Select("CategoryIDs", "PhotoIDs", "VideoIDs", "Title", "Description", "UpdatedAt").Updates(&d))
}
func (p *publishPlan) enqueue(tx *gorm.DB, ids []uint, at time.Time, auto bool) error {
	r := p.resource
	created := 0
	for _, d := range p.preview.Routes {
		if d.Blocked != "" || (auto && !d.Automatic) || (!auto && !slices.Contains(ids, d.TargetID)) {
			continue
		}
		key := fmt.Sprintf("%d/%d/%s", r.BotRecordID, r.ID, d.ChatID)
		task := model.TgPublishTask{
			OwnerID: r.OwnerID, BotRecordID: r.BotRecordID, ResourceID: r.ID, Title: p.preview.Content.Title,
			TargetID: d.TargetID, TargetTitle: d.TargetTitle, ChatID: d.ChatID, DiscussionID: d.DiscussionID,
			RuleID: d.RuleID, TemplateID: d.TemplateID, TemplateName: d.TemplateName, Categories: d.Categories,
			PhotoIDs: d.PhotoIDs, VideoIDs: d.VideoIDs, Caption: d.Caption, Protect: d.Protect,
			Mode: d.Mode, IntervalSeconds: d.IntervalSeconds, Automatic: auto,
			DedupeKey: &key, Status: "queued", NextAt: at, ScheduledAt: at,
		}
		if auto {
			if err := scheduleAutomaticPost(tx, &task); err != nil {
				return err
			}
		}
		if p.url != "" && strings.Contains(d.Caption, p.url) {
			task.ShareID = p.share.ID
			task.ShareURL = p.url
		}
		if tx.Create(&task).Error != nil {
			return errStorage
		}
		created++
	}
	if !auto && (created == 0 || created != len(ids)) {
		return errPublishChanged
	}
	return nil
}
func (s *TgBotService) writePublish(ctx context.Context, owner uint, in request.TgPublishSaveReq, submit *request.TgPublishSubmitReq) error {
	if in.Content == nil {
		return errPublishChanged
	}
	var r model.TgResource
	if err := s.db.WithContext(ctx).Select("bot_record_id").Where("id = ? AND owner_id = ?", in.ResourceID, owner).Take(&r).Error; err != nil {
		return fileResult(err)
	}
	return s.publishChange(ctx, owner, r.BotRecordID, func(tx *gorm.DB) error {
		var p publishPlan
		if err := publishScope(tx.Clauses(clause.Locking{Strength: "UPDATE"}), owner, r.BotRecordID).Where("id = ? AND status = ?", in.ResourceID, "ready").Take(&p.resource).Error; err != nil {
			return fileResult(err)
		}
		if err := p.prepare(tx, in.Content); err != nil {
			return err
		}
		if p.preview.Version != in.Version {
			return errPublishChanged
		}
		if err := p.save(tx); err != nil {
			return err
		}
		if submit == nil {
			return nil
		}
		at := time.Now().UTC()
		if submit.ScheduledAt != nil {
			if !submit.ScheduledAt.After(at) {
				return errors.New("请选择未来的发布时间")
			}
			at = submit.ScheduledAt.UTC()
		}
		return p.enqueue(tx, submit.TargetIDs, at, false)
	})
}
func (s *TgBotService) SaveTgPublishSelection(ctx context.Context, owner uint, in request.TgPublishSaveReq) error {
	return s.writePublish(ctx, owner, in, nil)
}
func (s *TgBotService) SubmitTgPublish(ctx context.Context, owner uint, in request.TgPublishSubmitReq) error {
	return s.writePublish(ctx, owner, in.TgPublishSaveReq, &in)
}

// 只在新合集确认时执行一次。自动收录、追加、编辑和历史资源不回扫，避免误发。
func prepareNewPublish(tx *gorm.DB, r model.TgResource, explicit []uint, automatic bool, scheduledAt *time.Time) error {
	p := publishPlan{resource: r}
	if err := p.loadContent(tx, nil); err != nil {
		if errors.Is(err, errStorage) {
			return err
		}
		return nil
	}
	if explicit != nil {
		p.preview.Content.CategoryIDs = explicit
		// 长时间上传期间若分类已删除，保留仓库文件，等待人工重新选择。
		if len(publishNames(p.preview.Categories, explicit)) != len(explicit) {
			return nil
		}
	}
	if len(p.preview.Content.CategoryIDs) == 0 && explicit == nil {
		return nil
	}
	if err := p.save(tx); err != nil {
		return err
	}
	if !automatic || len(p.preview.Content.CategoryIDs) == 0 {
		return nil
	}
	if err := p.loadAvailability(tx, true); err != nil {
		return err
	}
	if err := p.buildRoutes(tx); err != nil {
		return err
	}
	at := time.Now().UTC()
	if scheduledAt != nil && scheduledAt.After(at) {
		at = scheduledAt.UTC()
	}
	return p.enqueue(tx, nil, at, true)
}
