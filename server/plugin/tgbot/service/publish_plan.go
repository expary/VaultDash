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
	items     []model.TgResourceItem
	saved     model.TgPublishSelection
	share     model.TgShare
	url       string
	username  string
	receiver  bool
	warehouse bool
	// 只有新上传自动排队时才使用。手动选择目标不能触发自动分发。
	upload publishUploadOptions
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
	if scope().Select("id", "kind", "position", "file_name", "file_size", "mime_type", "file_id", "source_chat_id", "media_group_id").Where("resource_id = ?", r.ID).Order("position, id").Find(&p.items).Error != nil {
		return errStorage
	}
	allowed := make(map[uint]string)
	photos, replies, videos := []uint{}, []uint{}, []uint{}
	mainCount := p.upload.MainPhotoCount
	if mainCount < 1 || mainCount > 10 {
		mainCount = 10
	}
	v.Media = []res.TgPublishMedia{}
	for _, item := range p.items {
		k := publishKind(item)
		if k == "" {
			continue
		}
		allowed[item.ID] = k
		if k == "photo" {
			if len(photos) < mainCount {
				photos = append(photos, item.ID)
			} else if len(replies) < 1000 {
				replies = append(replies, item.ID)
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
		v.Content = request.TgPublishContent{Title: d.Title, Description: d.Description, CategoryIDs: d.CategoryIDs, Direct: d.Direct, CommentKeyword: d.CommentKeyword, Caption: d.Caption, TargetIDs: d.TargetIDs}
		// 编辑合集后已经删除的选择不再有效。保留仍然存在的选择，不自动换成其他文件。
		v.Content.PhotoIDs = slices.DeleteFunc(slices.Clone(d.PhotoIDs), func(id uint) bool { return allowed[id] != "photo" })
		v.Content.ReplyPhotoIDs = slices.DeleteFunc(slices.Clone(d.ReplyPhotoIDs), func(id uint) bool { return allowed[id] != "photo" })
		v.Content.VideoIDs = slices.DeleteFunc(slices.Clone(d.VideoIDs), func(id uint) bool { return allowed[id] != "video" })
	default:
		v.Content = request.TgPublishContent{Title: r.Title, Description: r.Description, CategoryIDs: publishTags(v.Categories, r.Title, r.Description, nil), PhotoIDs: photos, ReplyPhotoIDs: replies, VideoIDs: videos}
	}
	if content == nil && len(v.Categories) == 0 {
		v.Content.Direct = true
	}
	c := &v.Content
	if !c.Direct {
		c.CommentKeyword = ""
	} else if c.CommentKeyword != "" && !publishCategoryPattern.MatchString(c.CommentKeyword) {
		return errors.New("评论关键词仅支持 1 至 32 个文字、数字、下划线或短横线")
	}
	c.Title = strings.TrimSpace(c.Title)
	c.Description = strings.TrimSpace(c.Description)
	c.Caption = strings.TrimSpace(c.Caption)
	c.TargetIDs = append([]uint{}, c.TargetIDs...)
	c.ReplyPhotoIDs = append([]uint{}, c.ReplyPhotoIDs...)
	c.PhotoIDs = append([]uint{}, c.PhotoIDs...)
	c.VideoIDs = append([]uint{}, c.VideoIDs...)
	c.CategoryIDs = append([]uint{}, c.CategoryIDs...)
	if c.Title == "" || tokenInText.MatchString(c.Title+" "+c.Description+" "+c.Caption) || len(utf16.Encode([]rune(c.Caption))) > 1024 ||
		len(c.PhotoIDs) > 10 || len(c.ReplyPhotoIDs) > 1000 || len(c.VideoIDs) > 1000 ||
		!publishIDsValid(slices.Concat(c.PhotoIDs, c.ReplyPhotoIDs), allowed, "photo") || !publishIDsValid(c.VideoIDs, allowed, "video") {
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
		p.username = b.Username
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

// 主图分配、媒体勾选和模板上限只决定发哪些文件。回复的顺序和相册边界由入库记录决定。
func (p *publishPlan) replyBatches(photos, videos []uint) [][]uint {
	batches := [][]uint{}
	if len(photos)+len(videos) == 0 {
		return batches
	}
	selected := make(map[uint]bool, len(photos)+len(videos))
	for _, ids := range [][]uint{photos, videos} {
		for _, id := range ids {
			selected[id] = true
		}
	}
	type album struct{ chat, group string }
	positions := make(map[album]int)
	for _, item := range p.items {
		if !selected[item.ID] {
			continue
		}
		if item.MediaGroupID != "" && item.SourceChatID != "" {
			key := album{item.SourceChatID, item.MediaGroupID}
			if i, ok := positions[key]; ok && len(batches[i]) < 10 {
				batches[i] = append(batches[i], item.ID)
				continue
			}
			positions[key] = len(batches)
		}
		batches = append(batches, []uint{item.ID})
	}
	return batches
}

func (p *publishPlan) route(rule model.TgPublishRule, t model.TgPublishTarget, tpl model.TgPublishTemplate, matched []uint, used map[string]bool) res.TgPublishRoute {
	c := p.preview.Content
	r := res.TgPublishRoute{
		TargetID: t.ID, TargetTitle: t.Title, ChatID: t.ChatID,
		DiscussionID: t.DiscussionID, DiscussionTitle: t.DiscussionTitle,
		RuleID: rule.ID, Automatic: rule.Automatic, Categories: publishNames(p.preview.Categories, matched),
		TemplateID: tpl.ID, TemplateName: tpl.Name, Mode: tpl.Mode, CommentKeyword: tpl.CommentKeyword,
		Protect: tpl.Protect, IntervalSeconds: tpl.IntervalSeconds,
	}
	limit := tpl.PhotoCount
	if p.upload.MainPhotoCount > 0 {
		limit = p.upload.MainPhotoCount
	}
	r.PhotoIDs = c.PhotoIDs[:min(len(c.PhotoIDs), max(limit, 0))]
	r.ReplyPhotoIDs = []uint{}
	if tpl.Mode == "media" {
		r.ReplyPhotoIDs = append(r.ReplyPhotoIDs, c.PhotoIDs[len(r.PhotoIDs):]...)
		r.ReplyPhotoIDs = append(r.ReplyPhotoIDs, c.ReplyPhotoIDs...)
	}
	r.VideoIDs = []uint{}
	if tpl.Mode == "video" || tpl.Mode == "media" {
		r.VideoIDs = c.VideoIDs
		if tpl.VideoLimit > 0 && tpl.VideoLimit < len(c.VideoIDs) {
			r.VideoIDs = c.VideoIDs[:tpl.VideoLimit]
		}
	}
	r.ReplyBatches = p.replyBatches(r.ReplyPhotoIDs, r.VideoIDs)
	r.Caption = strings.TrimSpace(strings.NewReplacer(
		"{标题}", c.Title, "{纯标题}", publishPlainTitle(c.Title, p.preview.Categories), "{描述}", c.Description,
		"{分类}", strings.Join(publishNames(p.preview.Categories, c.CategoryIDs), "、"),
		"{主图数}", strconv.Itoa(len(r.PhotoIDs)), "{回复图片数}", strconv.Itoa(len(r.ReplyPhotoIDs)),
		"{视频数}", strconv.Itoa(len(c.VideoIDs)), "{大小}", fileBytes(p.resource.TotalSize), "{链接}", p.url,
	).Replace(tpl.Body))
	needsLink := strings.Contains(tpl.Body, "{链接}")
	if c.Caption != "" {
		r.Caption = c.Caption
		needsLink = tpl.Mode == "link"
		if needsLink && p.url != "" && !strings.Contains(r.Caption, p.url) {
			r.Caption += "\n" + p.url
		}
	}
	if tpl.Mode == "comment" {
		needsLink = true
		r.Caption += "\n\n在本帖下评论「" + tpl.CommentKeyword + "」（点按复制），@" + p.username + " 会私发领取链接。首次使用请在评论后打开 Bot，点击启动。"
	}
	switch {
	case tpl.Mode == "comment" && (t.DiscussionID == "" || t.Type != "channel"):
		r.Blocked = "评论私发仅支持已绑定讨论组的频道"
	case tpl.Mode == "comment" && (!publishCategoryPattern.MatchString(tpl.CommentKeyword) || strings.Contains(r.Caption, "{链接}") || commentSharePattern.MatchString(r.Caption)):
		r.Blocked = "请检查评论关键词，主帖不能包含资源分享链接"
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
	case len(r.ReplyPhotoIDs) > 1000:
		r.Blocked = "评论区图片最多 1000 张，请减少图片或增加主帖图片数量"
	case tpl.Mode == "video" && len(r.VideoIDs) == 0:
		r.Blocked = "请至少选择一个视频"
	case needsLink && (p.url == "" || !p.receiver):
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
	if scope().Order("id").Find(&rules).Error != nil ||
		targetNames(db, r.OwnerID, request.TgFileSearch{BotRecordID: r.BotRecordID}).Select(targetFields).Order("telegram_publish_targets.id").Find(&targets).Error != nil ||
		scope().Find(&templates).Error != nil || scope().Select("chat_id", "discussion_id").Where("resource_id = ? AND dedupe_key IS NOT NULL", r.ID).Find(&tasks).Error != nil {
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
	if v.Content.Direct {
		// 手动直发仍按当前账号与 Bot 过滤，最终只提交用户勾选的目标。
		protect := make(map[uint]bool)
		for _, rule := range rules {
			protect[rule.TargetID] = formats[rule.TemplateID].Protect
		}
		for _, t := range targets {
			if t.Enabled {
				tpl := model.TgPublishTemplate{Name: "直接发布", Mode: "media", Body: "{标题}\n{描述}", PhotoCount: 10, IntervalSeconds: 3, Protect: protect[t.ID]}
				if v.Content.CommentKeyword != "" {
					tpl.Mode, tpl.CommentKeyword = "comment", v.Content.CommentKeyword
				}
				v.Routes = append(v.Routes, p.route(model.TgPublishRule{Enabled: true}, t, tpl, v.Content.CategoryIDs, used))
			}
		}
		return nil
	}
	discussions := map[string]bool{}
	for _, rule := range rules {
		matched := matchPublishCategories(rule, v.Content.CategoryIDs)
		t, tpl := dest[rule.TargetID], formats[rule.TemplateID]
		if p.upload.TargetIDs != nil {
			if !slices.Contains(p.upload.TargetIDs, rule.TargetID) {
				continue
			}
			matched = v.Content.CategoryIDs
		} else if len(matched) == 0 {
			continue
		}
		if t.ID == 0 || tpl.ID == 0 {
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
	// 删除或停用目标后，不要让旧草稿重新勾选它。提交仍须按最新预览单独核验。
	c := &p.preview.Content
	available := map[uint]bool{}
	for _, route := range p.preview.Routes {
		available[route.TargetID] = route.Blocked == ""
	}
	if len(c.TargetIDs) > 100 {
		return errPublishConfig
	}
	c.TargetIDs = slices.DeleteFunc(c.TargetIDs, func(id uint) bool {
		ok := available[id]
		delete(available, id)
		return !ok
	})
	// 确认时用服务端查询结果重新计算。浏览器不能直接指定群号、file_id 或文案快照。
	// 私发链接不在主帖文案里，仍要让分享变更使旧预览失效。
	var privateURL string
	for _, route := range p.preview.Routes {
		if route.Mode == "comment" {
			privateURL = p.url
			break
		}
	}
	raw, err := json.Marshal([]any{p.resource.ID, p.resource.UpdatedAt, p.saved.UpdatedAt, p.preview, privateURL})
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
	if err := p.prepare(db, in.Content); err != nil {
		return p.preview, err
	}
	// 缩略图只用于管理端展示，不参与版本校验、自动分发或任务快照。
	profiles := chatProfiles{}
	bot := p.resource.BotRecordID
	for _, route := range p.preview.Routes {
		profiles.add(bot, route.ChatID, route.DiscussionID)
	}
	if err := profiles.load(db, owner); err != nil {
		return res.TgPublishPreview{}, err
	}
	for i := range p.preview.Routes {
		route := &p.preview.Routes[i]
		route.Group = profiles[chatKey{bot, route.ChatID}]
		route.Discussion = profiles[chatKey{bot, route.DiscussionID}]
	}
	return p.preview, nil
}
func (p *publishPlan) save(tx *gorm.DB) error {
	r, c := p.resource, p.preview.Content
	d := model.TgPublishSelection{
		ID: p.saved.ID, OwnerID: r.OwnerID, BotRecordID: r.BotRecordID, ResourceID: r.ID,
		CategoryIDs: c.CategoryIDs, PhotoIDs: c.PhotoIDs, VideoIDs: c.VideoIDs,
		Direct: c.Direct, CommentKeyword: c.CommentKeyword, Caption: c.Caption, ReplyPhotoIDs: c.ReplyPhotoIDs, TargetIDs: c.TargetIDs,
		Title: c.Title, Description: c.Description,
	}
	if d.ID == 0 {
		return fileResult(tx.Create(&d).Error)
	}
	return mutationResult(publishScope(tx.Model(&d), r.OwnerID, r.BotRecordID).Select("CategoryIDs", "PhotoIDs", "ReplyPhotoIDs", "VideoIDs", "Title", "Description", "Direct", "CommentKeyword", "Caption", "TargetIDs", "UpdatedAt").Updates(&d))
}
func (p *publishPlan) enqueue(tx *gorm.DB, ids []uint, at time.Time, auto bool) error {
	r := p.resource
	created := 0
	used := map[string]bool{}
	for _, d := range p.preview.Routes {
		if d.Blocked != "" || (auto && !d.Automatic) || (!auto && !slices.Contains(ids, d.TargetID)) {
			continue
		}
		if used[d.ChatID] || used[d.DiscussionID] {
			return errors.New("请勿同时发布到频道和关联讨论组")
		}
		used[d.ChatID] = true
		if d.DiscussionID != "" {
			used[d.DiscussionID] = true
		}
		key := fmt.Sprintf("%d/%d/%s", r.BotRecordID, r.ID, d.ChatID)
		task := model.TgPublishTask{
			OwnerID: r.OwnerID, BotRecordID: r.BotRecordID, ResourceID: r.ID, Title: p.preview.Content.Title,
			TargetID: d.TargetID, TargetTitle: d.TargetTitle, ChatID: d.ChatID, DiscussionID: d.DiscussionID,
			RuleID: d.RuleID, TemplateID: d.TemplateID, TemplateName: d.TemplateName, Categories: d.Categories,
			PhotoIDs: d.PhotoIDs, ReplyPhotoIDs: d.ReplyPhotoIDs, VideoIDs: d.VideoIDs, Caption: d.Caption, Protect: d.Protect,
			ReplyBatches: d.ReplyBatches,
			Mode:         d.Mode, CommentKeyword: d.CommentKeyword, IntervalSeconds: d.IntervalSeconds, Automatic: auto,
			DedupeKey: &key, Status: "queued", NextAt: at, ScheduledAt: at,
		}
		if auto {
			if err := scheduleAutomaticPost(tx, &task); err != nil {
				return err
			}
		}
		if p.url != "" && (d.Mode == "comment" || strings.Contains(d.Caption, p.url)) {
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
		if p.preview.Version != in.Version || !slices.Equal(p.preview.Content.TargetIDs, in.Content.TargetIDs) {
			return errPublishChanged
		}
		if submit != nil && (in.Content.Direct || len(in.Content.TargetIDs) > 0) && !slices.Equal(in.Content.TargetIDs, submit.TargetIDs) {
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

type publishUploadOptions struct {
	MainPhotoCount int
	Caption        string
	TargetIDs      []uint // nil 按分类路由，显式空列表不发给任何目标。
}

func prepareNewPublish(tx *gorm.DB, r model.TgResource, explicit []uint, automatic bool, scheduledAt *time.Time) error {
	return prepareUploadPublish(tx, r, explicit, automatic, scheduledAt, publishUploadOptions{})
}

// 只在新合集确认时执行一次。自动收录、追加、编辑和历史资源不回扫，避免误发。
func prepareUploadPublish(tx *gorm.DB, r model.TgResource, explicit []uint, automatic bool, scheduledAt *time.Time, options publishUploadOptions) error {
	p := publishPlan{resource: r, upload: options}
	if err := p.loadContent(tx, nil); err != nil {
		if errors.Is(err, errStorage) {
			return err
		}
		return nil
	}
	if explicit != nil {
		p.preview.Content.CategoryIDs = explicit
		// 上传期间若分类被删除，保留有效分类、媒体分配、文案和目标，交由人工确认。
		if names := publishNames(p.preview.Categories, explicit); len(names) != len(explicit) {
			p.preview.Content.CategoryIDs = publishTags(p.preview.Categories, "", "", names)
			automatic = false
		}
	}
	c := &p.preview.Content
	c.Caption = strings.TrimSpace(options.Caption)
	c.TargetIDs = slices.Clone(options.TargetIDs)
	custom := options.MainPhotoCount > 0 || c.Caption != "" || options.TargetIDs != nil
	if len(c.CategoryIDs) == 0 && explicit == nil && !custom {
		return nil
	}
	// 有明确目标的待发布合集，即使没有订阅，也能在后台直接检查和确认。
	c.Direct = options.TargetIDs != nil || (len(c.CategoryIDs) == 0 && custom)
	if err := p.save(tx); err != nil {
		return err
	}
	if !automatic || (options.TargetIDs == nil && len(c.CategoryIDs) == 0) || (options.TargetIDs != nil && len(options.TargetIDs) == 0) {
		return nil
	}
	// 自动任务一律从有效规则加载模板和时点，不使用手动直发路径。
	c.Direct = false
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
