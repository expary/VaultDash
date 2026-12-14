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

// 搜索、私聊选项和预览用同一个名称。群聊已移除时仍保留绑定时的名称和原聊天 ID。
const targetName = "COALESCE(c.title, telegram_publish_targets.title)"
const discussionName = "COALESCE(d.title, telegram_publish_targets.discussion_title)"
const targetFields = `telegram_publish_targets.id, telegram_publish_targets.owner_id, telegram_publish_targets.bot_record_id,
 telegram_publish_targets.created_at, telegram_publish_targets.updated_at, telegram_publish_targets.chat_id,
 telegram_publish_targets.type, telegram_publish_targets.enabled, telegram_publish_targets.discussion_id, ` +
	targetName + " AS title, " + discussionName + " AS discussion_title"

func targetNames(db *gorm.DB, owner uint, q request.TgFileSearch) *gorm.DB {
	db = fileQuery(db, "telegram_publish_targets", owner, q, targetName, "telegram_publish_targets.chat_id", discussionName, "telegram_publish_targets.discussion_id").
		Joins("LEFT JOIN telegram_bot_groups c ON c.bot_record_id = telegram_publish_targets.bot_record_id AND c.chat_id = telegram_publish_targets.chat_id").
		Joins("LEFT JOIN telegram_bot_groups d ON d.bot_record_id = telegram_publish_targets.bot_record_id AND d.chat_id = telegram_publish_targets.discussion_id")
	if q.Status != "" {
		db = db.Where("enabled = ?", q.Status == "enabled")
	}
	return db
}

func (s *TgBotService) GetTgPublishTargetList(ctx context.Context, owner uint, q request.TgFileSearch) ([]model.TgPublishTarget, int64, error) {
	db := s.db.WithContext(ctx)
	rows, total, err := filePage[model.TgPublishTarget](targetNames(db, owner, q), targetFields, "telegram_publish_targets.id DESC", q)
	if err != nil {
		return nil, 0, err
	}
	profiles := chatProfiles{}
	for _, r := range rows {
		profiles.add(r.BotRecordID, r.ChatID, r.DiscussionID)
	}
	if err := profiles.load(db, owner); err != nil {
		return nil, 0, err
	}
	for i := range rows {
		r := &rows[i]
		r.Group = profiles[chatKey{r.BotRecordID, r.ChatID}]
		r.Discussion = profiles[chatKey{r.BotRecordID, r.DiscussionID}]
	}
	return rows, total, nil
}
func (s *TgBotService) GetTgPublishTemplateList(ctx context.Context, owner uint, q request.TgFileSearch) ([]model.TgPublishTemplate, int64, error) {
	db := fileQuery(s.db.WithContext(ctx), "telegram_publish_templates", owner, q, "name", "body")
	return filePage[model.TgPublishTemplate](db, "*", "id DESC", q)
}
func (s *TgBotService) GetTgPublishRuleList(ctx context.Context, owner uint, q request.TgFileSearch) ([]res.TgPublishRuleInfo, int64, error) {
	const name = "COALESCE(c.title, g.title)"
	db := fileQuery(s.db.WithContext(ctx), "telegram_publish_rules", owner, q, name, "g.chat_id", "t.name").
		Joins("JOIN telegram_publish_targets g ON g.id = telegram_publish_rules.target_id AND g.owner_id = telegram_publish_rules.owner_id AND g.bot_record_id = telegram_publish_rules.bot_record_id").
		Joins("JOIN telegram_publish_templates t ON t.id = telegram_publish_rules.template_id AND t.owner_id = telegram_publish_rules.owner_id AND t.bot_record_id = telegram_publish_rules.bot_record_id").
		Joins("LEFT JOIN telegram_bot_groups c ON c.bot_record_id = g.bot_record_id AND c.chat_id = g.chat_id")
	if q.Status != "" {
		db = db.Where("telegram_publish_rules.enabled = ?", q.Status == "enabled")
	}
	rows, total, err := filePage[res.TgPublishRuleInfo](db, "telegram_publish_rules.*, "+name+" AS target_title, g.chat_id, g.type, t.name AS template_name", "telegram_publish_rules.id DESC", q)
	if err != nil || len(rows) == 0 {
		return rows, total, err
	}
	var bots []uint
	profiles := chatProfiles{}
	for _, r := range rows {
		bots = append(bots, r.BotRecordID)
		profiles.add(r.BotRecordID, r.ChatID)
	}
	if err := profiles.load(s.db.WithContext(ctx), owner); err != nil {
		return nil, 0, err
	}
	categories, err := publishCategories(s.db.WithContext(ctx), owner, bots)
	for i, r := range rows {
		rows[i].Group = profiles[chatKey{r.BotRecordID, r.ChatID}]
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
	db := fileQuery(s.db.WithContext(ctx), "telegram_publish_tasks", owner, q, "telegram_publish_tasks.title", "target_title", "telegram_publish_tasks.chat_id", "template_name", "c.title", "d.title")
	if q.Keyword != "" {
		db = db.Joins("LEFT JOIN telegram_bot_groups c ON c.bot_record_id = telegram_publish_tasks.bot_record_id AND c.chat_id = telegram_publish_tasks.chat_id").
			Joins("LEFT JOIN telegram_bot_groups d ON d.bot_record_id = telegram_publish_tasks.bot_record_id AND d.chat_id = telegram_publish_tasks.discussion_id")
	}
	if q.ResourceID != 0 {
		db = db.Where("resource_id = ?", q.ResourceID)
	}
	if q.Status != "" {
		db = db.Where("status = ?", q.Status)
	}
	if q.Kind == "queue" {
		db = db.Where("status NOT IN ?", []string{"cancelled", "success"})
	}
	rows, total, err := filePage[model.TgPublishTask](db, "telegram_publish_tasks.*", "telegram_publish_tasks.id DESC", q)
	if err != nil {
		return nil, 0, err
	}
	profiles := chatProfiles{}
	for _, r := range rows {
		profiles.add(r.BotRecordID, r.ChatID, r.DiscussionID)
	}
	if err := profiles.load(s.db.WithContext(ctx), owner); err != nil {
		return nil, 0, err
	}
	for i := range rows {
		r := &rows[i]
		r.Group = profiles[chatKey{r.BotRecordID, r.ChatID}]
		r.Discussion = profiles[chatKey{r.BotRecordID, r.DiscussionID}]
	}
	return rows, total, nil
}
