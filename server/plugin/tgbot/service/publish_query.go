package service

import (
	"context"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	res "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"gorm.io/gorm"
)

func (s *TgBotService) GetTgPublishCategoryList(ctx context.Context, owner uint, q request.TgFileSearch) ([]model.TgPublishCategory, int64, error) {
	db := fileQuery(s.db.WithContext(ctx), "telegram_publish_categories", owner, q, "name")
	return filePage[model.TgPublishCategory](db, "*", "id DESC", q)
}
func (s *TgBotService) GetTgPublishTargetList(ctx context.Context, owner uint, q request.TgFileSearch) ([]model.TgPublishTarget, int64, error) {
	db := fileQuery(s.db.WithContext(ctx), "telegram_publish_targets", owner, q, "title", "chat_id", "discussion_title", "discussion_id")
	if q.Status != "" {
		db = db.Where("enabled = ?", q.Status == "enabled")
	}
	return filePage[model.TgPublishTarget](db, "*", "id DESC", q)
}
func (s *TgBotService) GetTgPublishTemplateList(ctx context.Context, owner uint, q request.TgFileSearch) ([]model.TgPublishTemplate, int64, error) {
	db := fileQuery(s.db.WithContext(ctx), "telegram_publish_templates", owner, q, "name", "body")
	return filePage[model.TgPublishTemplate](db, "*", "id DESC", q)
}
func (s *TgBotService) GetTgPublishRuleList(ctx context.Context, owner uint, q request.TgFileSearch) ([]res.TgPublishRuleInfo, int64, error) {
	db := fileQuery(s.db.WithContext(ctx), "telegram_publish_rules", owner, q, "g.title", "g.chat_id", "t.name").Joins("JOIN telegram_publish_targets g ON g.id = telegram_publish_rules.target_id AND g.owner_id = telegram_publish_rules.owner_id AND g.bot_record_id = telegram_publish_rules.bot_record_id").Joins("JOIN telegram_publish_templates t ON t.id = telegram_publish_rules.template_id AND t.owner_id = telegram_publish_rules.owner_id AND t.bot_record_id = telegram_publish_rules.bot_record_id")
	if q.Status != "" {
		db = db.Where("telegram_publish_rules.enabled = ?", q.Status == "enabled")
	}
	rows, total, err := filePage[res.TgPublishRuleInfo](db, "telegram_publish_rules.*, g.title AS target_title, g.chat_id, t.name AS template_name", "telegram_publish_rules.id DESC", q)
	if err != nil || len(rows) == 0 {
		return rows, total, err
	}
	var bots []uint
	for _, r := range rows {
		bots = append(bots, r.BotRecordID)
	}
	categories, err := publishCategories(s.db.WithContext(ctx), owner, bots)
	for i, r := range rows {
		rows[i].Categories = publishNames(categories[r.BotRecordID], r.CategoryIDs)
	}
	return rows, total, err
}
func publishCategories(db *gorm.DB, owner uint, bots []uint) (map[uint][]model.TgPublishCategory, error) {
	var rows []model.TgPublishCategory
	if db.Where("owner_id = ? AND bot_record_id IN ?", owner, bots).Order("id").Find(&rows).Error != nil {
		return nil, errStorage
	}
	categories := make(map[uint][]model.TgPublishCategory)
	for _, c := range rows {
		categories[c.BotRecordID] = append(categories[c.BotRecordID], c)
	}
	return categories, nil
}
func publishNames(categories []model.TgPublishCategory, ids []uint) []string {
	labels := make(map[uint]string, len(categories))
	for _, c := range categories {
		labels[c.ID] = c.Name
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if v := labels[id]; v != "" {
			names = append(names, v)
		}
	}
	return names
}

// 只识别标题与描述中的独立标签，避免附件名或转发正文中的词语触发自动分发。
func publishTags(categories []model.TgPublishCategory, title, description string, explicit []string) []uint {
	tags := make(map[string]bool)
	for _, v := range explicit {
		tags[v] = true
	}
	for _, v := range strings.Fields(title + " " + description) {
		if strings.HasPrefix(v, "#") {
			tags[strings.TrimPrefix(v, "#")] = true
		}
	}
	ids := make([]uint, 0)
	for _, c := range categories {
		if tags[c.Name] && len(ids) < 100 {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

func (s *TgBotService) GetTgPublishResourceList(ctx context.Context, owner uint, q request.TgFileSearch) ([]res.TgPublishResource, int64, error) {
	db := s.db.WithContext(ctx)
	query := fileQuery(db, "telegram_resources", owner, q, "title", "description").Where("status = ?", "ready")
	const count = "(SELECT COUNT(*) FROM telegram_publish_tasks t WHERE t.owner_id = telegram_resources.owner_id AND t.resource_id = telegram_resources.id AND t.dedupe_key IS NOT NULL)"
	if q.Status == "pending" {
		query = query.Where(count + " = 0")
	} else if q.Status == "submitted" {
		query = query.Where(count + " > 0")
	}
	rows, total, err := filePage[res.TgPublishResource](query, "telegram_resources.*, "+count+" AS task_count", "id DESC", q)
	if err != nil || len(rows) == 0 {
		return rows, total, err
	}
	var ids, bots []uint
	for _, r := range rows {
		bots = append(bots, r.BotRecordID)
		ids = append(ids, r.ID)
	}
	categories, err := publishCategories(db, owner, bots)
	if err != nil {
		return nil, 0, err
	}
	var choices []model.TgPublishSelection
	if db.Select("resource_id", "category_ids").Where("owner_id = ? AND resource_id IN ?", owner, ids).Find(&choices).Error != nil {
		return nil, 0, errStorage
	}
	saved := make(map[uint][]uint)
	for _, c := range choices {
		saved[c.ResourceID] = c.CategoryIDs
	}
	for i, r := range rows {
		cats := categories[r.BotRecordID]
		ids, ok := saved[r.ID]
		if !ok {
			ids = publishTags(cats, r.Title, r.Description, nil)
		}
		rows[i].Categories = publishNames(cats, ids)
	}
	return rows, total, nil
}
func (s *TgBotService) GetTgPublishTaskList(ctx context.Context, owner uint, q request.TgFileSearch) ([]model.TgPublishTask, int64, error) {
	db := fileQuery(s.db.WithContext(ctx), "telegram_publish_tasks", owner, q, "title", "target_title", "chat_id", "template_name")
	if q.ResourceID != 0 {
		db = db.Where("resource_id = ?", q.ResourceID)
	}
	if q.Status != "" {
		db = db.Where("status = ?", q.Status)
	}
	if q.Kind == "queue" {
		db = db.Where("status NOT IN ?", []string{"cancelled", "success"})
	}
	return filePage[model.TgPublishTask](db, "*", "id DESC", q)
}
