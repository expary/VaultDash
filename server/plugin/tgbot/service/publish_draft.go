package service

import (
	"context"
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"gorm.io/gorm"
)

type draftPublishChoices struct {
	options []model.TgPublishCategory
	ids     []uint
}

func draftCategories(db *gorm.DB, d model.TgFileDraft, r model.TgResource) (draftPublishChoices, error) {
	var c draftPublishChoices
	if publishScope(db, d.OwnerID, d.BotRecordID).Order("id").Find(&c.options).Error != nil {
		return c, errStorage
	}
	if !d.PublishCategoriesSet {
		c.ids = publishTags(c.options, r.Title, r.Description, nil)
	} else {
		for _, cat := range c.options {
			if slices.Contains(d.PublishCategoryIDs, cat.ID) {
				c.ids = append(c.ids, cat.ID)
			}
		}
	}
	return c, nil
}

func (c draftPublishChoices) labels() string {
	if len(c.ids) == 0 {
		return "未分类"
	}
	return html.EscapeString(fileShort(strings.Join(publishNames(c.options, c.ids), "、"), 180))
}

type draftChoice struct {
	id    uint
	label string
}

// 分类和目标共用分页和操作校验。回调只能选择这一页出现的条目，重放不会翻转选择。
func draftPicker(d *model.TgFileDraft, action string, all []draftChoice, targets bool) (fileKeys, bool) {
	const pageSize = 8
	parts := strings.Split(action, ".")
	page, err := strconv.ParseUint(parts[0], 10, 32)
	if err != nil || len(all) == 0 || page > uint64((len(all)-1)/pageSize) {
		return nil, false
	}
	start := int(page) * pageSize
	options := all[start:min(start+pageSize, len(all))]
	ids, set := &d.PublishCategoryIDs, &d.PublishCategoriesSet
	prefix, columns := "cats.", 2
	if targets {
		ids, set = &d.PublishTargetIDs, &d.PublishTargetsSet
		prefix, columns = "to.", 1
	}
	if len(parts) > 1 {
		switch {
		case len(parts) == 2 && (parts[1] == "clear" || targets && parts[1] == "reset"):
			*ids, *set = nil, parts[1] == "clear"
		case len(parts) == 3 && (parts[1] == "add" || parts[1] == "drop"):
			id, err := strconv.ParseUint(parts[2], 10, strconv.IntSize)
			if err != nil || !slices.ContainsFunc(options, func(c draftChoice) bool { return c.id == uint(id) }) {
				return nil, false
			}
			*set = true
			if parts[1] == "drop" {
				*ids = slices.DeleteFunc(*ids, func(v uint) bool { return v == uint(id) })
			} else if !slices.Contains(*ids, uint(id)) && len(*ids) < 100 {
				*ids = append(*ids, uint(id))
				slices.Sort(*ids)
			}
		default:
			return nil, false
		}
	}
	key := func(label, cmd string) fileButton { return draftKey(*d, label, prefix+cmd) }
	var keys fileKeys
	for i, c := range options {
		if i%columns == 0 {
			keys = append(keys, []fileButton{})
		}
		label, op := c.label, "add"
		if slices.Contains(*ids, c.id) {
			label, op = "✓ "+label, "drop"
		}
		keys[i/columns] = append(keys[i/columns], key(label, fmt.Sprintf("%d.%s.%d", page, op, c.id)))
	}
	var nav []fileButton
	if page > 0 {
		nav = append(nav, key("上一页", strconv.FormatUint(page-1, 10)))
	}
	if start+pageSize < len(all) {
		nav = append(nav, key("下一页", strconv.FormatUint(page+1, 10)))
	}
	if len(nav) > 0 {
		keys = append(keys, nav)
	}
	done := draftKey(*d, "完成选择", "preview")
	if targets {
		keys = append(keys, []fileButton{key("清空目标", parts[0]+".clear"), key("按分类匹配", parts[0]+".reset")}, []fileButton{done})
	} else {
		keys = append(keys, []fileButton{key("清空分类", parts[0]+".clear"), done})
	}
	return keys, len(parts) > 1
}

func (s *TgBotService) pickDraftCategories(ctx context.Context, token string, d model.TgFileDraft, action string) error {
	db := s.db.WithContext(ctx)
	var r model.TgResource
	if err := publishScope(db, d.OwnerID, d.BotRecordID).Where("id = ? AND status = 'draft'", d.ResourceID).Take(&r).Error; err != nil {
		return fileResult(err)
	}
	c, err := draftCategories(db, d, r)
	if err != nil {
		return err
	}
	if len(c.options) == 0 {
		return s.showDraft(ctx, token, d, false)
	}
	options := make([]draftChoice, 0, len(c.options))
	for _, cat := range c.options {
		options = append(options, draftChoice{cat.ID, fileShort(cat.Name, 16)})
	}
	d.PublishCategoryIDs = c.ids
	keys, changed := draftPicker(&d, action, options, false)
	if keys == nil {
		return nil
	}
	if changed {
		if err := updateDraftOptions(db, &d, "PublishCategoriesSet", "PublishCategoryIDs"); err != nil {
			return err
		}
	}
	c.ids = d.PublishCategoryIDs
	text := fmt.Sprintf("<b>%s</b>\n已选 %d / 100　%s\n可多选。手动选择将覆盖标题中的分类标签，保存合集后才会发布。", html.EscapeString(r.Title), len(c.ids), c.labels())
	return s.displayDraft(ctx, token, d, text, keys)
}

// 只有上传管理员本人私聊中的新建合集可以选择发布目标。仓库群、追加和自动收录不展示目标列表。
func privatePublishDraft(d model.TgFileDraft) bool {
	return d.ID != 0 && d.AppendTo == 0 && d.Album == "" && d.SourceChatID == d.UserID && validTelegramNumber(d.UserID)
}

func draftPublishOptions(d model.TgFileDraft) publishUploadOptions {
	var options publishUploadOptions
	if privatePublishDraft(d) {
		options.MainPhotoCount, options.Caption = d.PublishMainPhotoCount, d.PublishCaption
		if d.PublishTargetsSet {
			// 清空目标必须保留空数组，不能退回按分类自动发布。
			options.TargetIDs = append([]uint{}, d.PublishTargetIDs...)
		}
	}
	return options
}

func draftKey(d model.TgFileDraft, label, action string) fileButton {
	return fileAction(label, fmt.Sprintf("in:%s:%d", action, d.ID))
}

func updateDraftOptions(db *gorm.DB, d *model.TgFileDraft, fields ...string) error {
	return mutationResult(publishScope(db.Model(d), d.OwnerID, d.BotRecordID).
		Where("notice_id = ? AND user_id = ? AND source_chat_id = ?", d.NoticeID, d.UserID, d.SourceChatID).
		Select(append(fields, "UpdatedAt")).Updates(d))
}

func draftMainPhotoLabel(n int) string {
	if n == 0 {
		return "按模板选图，直接发布默认前 10 张"
	}
	return fmt.Sprintf("前 %d 张图片", n)
}

func (s *TgBotService) pickDraftMainPhotos(ctx context.Context, token string, d model.TgFileDraft, command string) error {
	if command != "/photos" {
		n, err := strconv.ParseUint(strings.TrimPrefix(command, "/photos."), 10, 8)
		if err != nil || n > 10 {
			return nil
		}
		d.PublishMainPhotoCount = int(n)
		if err := updateDraftOptions(s.db.WithContext(ctx), &d, "PublishMainPhotoCount"); err != nil {
			return err
		}
		return s.showDraft(ctx, token, d, true)
	}
	text := "<b>主帖图片</b>　" + draftMainPhotoLabel(d.PublishMainPhotoCount) + "\n按上传顺序选择前几张图片，图片不足时使用全部。视频和文字不占张数。\n直接发布或使用「图文混排」模板时，其余图片和视频按入库顺序回复主帖。同一相册里的图片和视频一起发，单独上传的仍单发。\n例如上传 5 张图片，选 2 张作主图，剩下 3 张发到评论区。选 5 张就只发主帖。"
	keys := make(fileKeys, 2)
	for i := 1; i <= 10; i++ {
		label := strconv.Itoa(i)
		if i == d.PublishMainPhotoCount {
			label = "✓ " + label
		}
		row := (i - 1) / 5
		keys[row] = append(keys[row], draftKey(d, label, fmt.Sprintf("photos.%d", i)))
	}
	keys = append(keys, []fileButton{draftKey(d, "恢复默认", "photos.0"), draftKey(d, "返回合集", "preview")})
	return s.displayDraft(ctx, token, d, text, keys)
}

func (s *TgBotService) showDraftCaption(ctx context.Context, token string, d model.TgFileDraft) error {
	text := "<b>主帖文案</b>\n发送 <code>/caption 这里写文案</code>，可以换行。仅对本次发布生效，普通文字仍按文件内容收录。"
	var keys fileKeys
	if d.PublishCaption != "" {
		text += "\n<blockquote>" + html.EscapeString(d.PublishCaption) + "</blockquote>"
		keys = append(keys, []fileButton{draftKey(d, "清除自定义文案", "caption.clear")})
	}
	keys = append(keys, []fileButton{draftKey(d, "返回合集", "preview")})
	return s.displayDraft(ctx, token, d, text, keys)
}

func (s *TgBotService) setDraftCaption(ctx context.Context, token string, d model.TgFileDraft, caption string) error {
	if tokenInText.MatchString(caption) || len(utf16.Encode([]rune(caption))) > 1024 {
		s.fileNotice(ctx, token, d.SourceChatID, 0, "请检查文案，避免包含 Bot Token 或超过 1024 个字符。原文案已保留。", nil)
		return nil
	}
	d.PublishCaption = caption
	if err := updateDraftOptions(s.db.WithContext(ctx), &d, "PublishCaption"); err != nil {
		return err
	}
	return s.showDraft(ctx, token, d, false)
}

type draftTarget struct {
	model.TgPublishTarget
	rule model.TgPublishRule
}

func (t draftTarget) timing() string {
	if !t.rule.Automatic {
		return "后台确认"
	}
	if len(t.rule.Schedule) > 0 {
		return "定时定量"
	}
	return "立即发布"
}

func draftTargets(db *gorm.DB, d model.TgFileDraft) ([]draftTarget, error) {
	var targets []model.TgPublishTarget
	var rules []model.TgPublishRule
	q := request.TgFileSearch{BotRecordID: d.BotRecordID, Status: "enabled"}
	if targetNames(db, d.OwnerID, q).Select(targetFields).Order("telegram_publish_targets.id").Find(&targets).Error != nil ||
		publishScope(db, d.OwnerID, d.BotRecordID).Where("enabled = ?", true).Find(&rules).Error != nil {
		return nil, errStorage
	}
	byTarget := make(map[uint]model.TgPublishRule, len(rules))
	for _, rule := range rules {
		byTarget[rule.TargetID] = rule
	}
	options := make([]draftTarget, 0, len(targets))
	for _, t := range targets {
		options = append(options, draftTarget{t, byTarget[t.ID]})
	}
	return options, nil
}

const noDraftTargets = "请先在后台「TG 发布管理 → 发布目标」添加并启用此 Bot 的频道或群组。"

func draftPublishSummary(db *gorm.DB, d model.TgFileDraft, categories []uint) (string, error) {
	options, err := draftTargets(db, d)
	if err != nil {
		return "", err
	}
	text := "\n主帖　" + draftMainPhotoLabel(d.PublishMainPhotoCount)
	if d.PublishCaption == "" {
		text += " · 默认文案"
	} else {
		text += "\n文案　" + html.EscapeString(fileShort(d.PublishCaption, 150))
	}
	if len(options) == 0 {
		return text + "\n" + noDraftTargets, nil
	}
	if d.PublishTargetsSet && len(d.PublishTargetIDs) == 0 {
		return text + "\n已清空目标，本次不会自动发布。", nil
	}
	var labels []string
	for _, t := range options {
		if d.PublishTargetsSet {
			if !slices.Contains(d.PublishTargetIDs, t.ID) {
				continue
			}
		} else if len(matchPublishCategories(t.rule, categories)) == 0 {
			continue
		}
		labels = append(labels, fileShort(t.Title, 24)+"（"+t.timing()+"）")
	}
	if d.PublishTargetsSet && len(labels) < len(d.PublishTargetIDs) {
		text += "\n部分目标已停用或移除，请重新选择。"
	}
	if len(labels) == 0 {
		return text + "\n未匹配到目标。点击「发布目标」指定频道或群组。", nil
	}
	prefix := "分类匹配"
	if d.PublishTargetsSet {
		prefix = "已指定"
	}
	text += fmt.Sprintf("\n%s %d 个目标　%s", prefix, len(labels), html.EscapeString(fileShort(strings.Join(labels, "、"), 160)))
	return text + "\n自动目标按规则排队，其他目标到后台「待发布」确认。点「仅入库」可跳过自动发布。", nil
}

func (s *TgBotService) pickDraftTargets(ctx context.Context, token string, d model.TgFileDraft, action string) error {
	db := s.db.WithContext(ctx)
	all, err := draftTargets(db, d)
	if err != nil {
		return err
	}
	options := make([]draftChoice, 0, len(all))
	for _, t := range all {
		kind := "群组"
		if t.Type == "channel" {
			kind = "频道"
		}
		label := fmt.Sprintf("%s #%d %s · %s", kind, t.ID, fileShort(t.Title, 16), t.timing())
		options = append(options, draftChoice{t.ID, label})
	}
	// 列表变化后仍允许清空或恢复按分类匹配，不依赖旧按钮所在的页码。
	_, op, _ := strings.Cut(action, ".")
	if op == "clear" || op == "reset" {
		action = "0." + op
	}
	keys, changed := draftPicker(&d, action, options, true)
	// 本人当前草稿的增删按钮已失效时，不能静默沿用原订阅或原目标。
	stale := keys == nil && (strings.HasPrefix(op, "add.") || strings.HasPrefix(op, "drop."))
	if keys == nil && (stale || op == "clear" || op == "reset") {
		d.PublishTargetsSet, d.PublishTargetIDs, changed = op != "reset", nil, true
	}
	if changed {
		if err := updateDraftOptions(db, &d, "PublishTargetsSet", "PublishTargetIDs"); err != nil {
			return err
		}
	}
	if keys == nil {
		if stale {
			s.fileNotice(ctx, token, d.SourceChatID, 0, "目标列表已变化，已清空选择，本次不会自动发布。请重新选择目标。", nil)
		}
		return s.showDraft(ctx, token, d, false)
	}
	text := "<b>发布目标</b>　按分类匹配"
	if d.PublishTargetsSet {
		text = fmt.Sprintf("<b>发布目标</b>　已指定 %d / 100", len(d.PublishTargetIDs))
	}
	text += "\n可多选。指定后仅处理勾选的频道或群组，清空后不自动发布。\n保存时，自动目标按各自规则排队，其他目标请在后台「待发布」中确认。"
	return s.displayDraft(ctx, token, d, text, keys)
}
