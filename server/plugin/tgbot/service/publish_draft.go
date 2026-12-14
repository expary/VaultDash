package service

import (
	"context"
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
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

// 回调沿用收录会话的管理员、聊天、草稿和消息校验。使用明确的增删操作，重放不会翻转选择。
func (s *TgBotService) pickDraftCategories(ctx context.Context, token string, d model.TgFileDraft, action string) error {
	const pageSize = 8
	parts := strings.Split(action, ".")
	page, err := strconv.ParseUint(parts[0], 10, 32)
	if err != nil || len(parts) > 3 {
		return nil
	}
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
	if page > uint64((len(c.options)-1)/pageSize) {
		return nil
	}
	start := int(page) * pageSize
	options := c.options[start:min(start+pageSize, len(c.options))]
	if len(parts) > 1 {
		switch {
		case len(parts) == 2 && parts[1] == "clear":
			c.ids = []uint{}
		case len(parts) == 3 && (parts[1] == "add" || parts[1] == "drop"):
			id, err := strconv.ParseUint(parts[2], 10, strconv.IntSize)
			if err != nil || !slices.ContainsFunc(options, func(cat model.TgPublishCategory) bool { return cat.ID == uint(id) }) {
				return nil
			}
			if parts[1] == "drop" {
				c.ids = slices.DeleteFunc(c.ids, func(v uint) bool { return v == uint(id) })
			} else if !slices.Contains(c.ids, uint(id)) && len(c.ids) < 100 {
				c.ids = append(c.ids, uint(id))
				slices.Sort(c.ids)
			}
		default:
			return nil
		}
		d.PublishCategoriesSet, d.PublishCategoryIDs = true, c.ids
		result := publishScope(db.Model(&d), d.OwnerID, d.BotRecordID).Where("notice_id = ? AND user_id = ? AND source_chat_id = ?", d.NoticeID, d.UserID, d.SourceChatID).Select("PublishCategoriesSet", "PublishCategoryIDs", "UpdatedAt").Updates(&d)
		if err := mutationResult(result); err != nil {
			return err
		}
	}
	key := func(label, cmd string) fileButton { return fileAction(label, fmt.Sprintf("in:cats.%s:%d", cmd, d.ID)) }
	var keys fileKeys
	for i, cat := range options {
		if i%2 == 0 {
			keys = append(keys, []fileButton{})
		}
		label, op := fileShort(cat.Name, 16), "add"
		if slices.Contains(c.ids, cat.ID) {
			label, op = "✓ "+label, "drop"
		}
		keys[i/2] = append(keys[i/2], key(label, fmt.Sprintf("%d.%s.%d", page, op, cat.ID)))
	}
	var nav []fileButton
	if page > 0 {
		nav = append(nav, key("上一页", strconv.FormatUint(page-1, 10)))
	}
	if start+pageSize < len(c.options) {
		nav = append(nav, key("下一页", strconv.FormatUint(page+1, 10)))
	}
	if len(nav) > 0 {
		keys = append(keys, nav)
	}
	keys = append(keys, []fileButton{key("清空分类", parts[0]+".clear"), fileAction("完成选择", fmt.Sprintf("in:preview:%d", d.ID))})
	text := fmt.Sprintf("<b>%s</b>\n已选 %d / 100　%s\n可多选。手动选择将覆盖标题中的分类标签，保存合集后才会发布。", html.EscapeString(r.Title), len(c.ids), c.labels())
	return s.displayDraft(ctx, token, d, text, keys)
}
