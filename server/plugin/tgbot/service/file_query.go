package service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	res "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"gorm.io/gorm"
)

// table 和 columns 只来自下面的固定查询，筛选值全部使用占位符。
func fileQuery(db *gorm.DB, table string, owner uint, q request.TgFileSearch, columns ...string) *gorm.DB {
	db = db.Table(table).Where(table+".owner_id = ?", owner)
	if q.BotRecordID != 0 {
		db = db.Where(table+".bot_record_id = ?", q.BotRecordID)
	}
	if q.StartCreatedAt != nil {
		db = db.Where(table+".created_at >= ?", *q.StartCreatedAt)
	}
	if q.EndCreatedAt != nil {
		db = db.Where(table+".created_at <= ?", *q.EndCreatedAt)
	}
	if k := strings.TrimSpace(q.Keyword); k != "" {
		pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(k) + "%"
		var conditions []string
		var values []any
		for _, col := range columns {
			conditions = append(conditions, col+" LIKE ? ESCAPE '!'")
			values = append(values, pattern)
		}
		if id, err := strconv.ParseUint(k, 10, 63); err == nil {
			conditions = append(conditions, table+".id = ?")
			values = append(values, id)
		}
		db = db.Where("("+strings.Join(conditions, " OR ")+")", values...)
	}
	return db
}

func filePage[T any](db *gorm.DB, fields, order string, q request.TgFileSearch) ([]T, int64, error) {
	var count int64
	rows := make([]T, 0)
	if db.Count(&count).Error != nil {
		return nil, 0, errStorage
	}
	if count > 0 && db.Select(fields).Scopes(q.Paginate()).Order(order).Find(&rows).Error != nil {
		return nil, 0, errStorage
	}
	return rows, count, nil
}

func (s *TgBotService) GetTgWarehouseList(ctx context.Context, owner uint, q request.TgFileSearch) ([]res.TgWarehouseInfo, int64, error) {
	db := fileQuery(s.db.WithContext(ctx), "telegram_warehouses", owner, q, "name", "telegram_warehouses.chat_id", "g.title")
	if q.Keyword != "" {
		db = db.Joins("LEFT JOIN telegram_bot_groups g ON g.bot_record_id = telegram_warehouses.bot_record_id AND g.chat_id = telegram_warehouses.chat_id")
	}
	if q.Status != "" {
		db = db.Where("enabled = ?", q.Status == "enabled")
	}
	const fields = `telegram_warehouses.*, (SELECT COUNT(*) FROM telegram_upload_applications a
		WHERE a.owner_id = telegram_warehouses.owner_id AND a.bot_record_id = telegram_warehouses.bot_record_id) AS pending_applications`
	rows, total, err := filePage[res.TgWarehouseInfo](db, fields, "id DESC", q)
	if err != nil || len(rows) == 0 {
		return rows, total, err
	}
	var ids, bots []uint
	var chats []string
	for _, r := range rows {
		ids = append(ids, r.ID)
		bots = append(bots, r.BotRecordID)
		chats = append(chats, r.ChatID)
	}
	var groups []model.TgBotGroup
	var receivers []model.TgFileConfig
	var stats []struct {
		WarehouseID              uint
		ResourceCount, FileCount int
		TotalSize                int64
	}
	if s.db.WithContext(ctx).Select("bot_record_id", "status").Where("owner_id = ? AND bot_record_id IN ?", owner, bots).Find(&receivers).Error != nil ||
		s.db.WithContext(ctx).Where("bot_record_id IN ? AND chat_id IN ?", bots, chats).Find(&groups).Error != nil ||
		s.db.WithContext(ctx).Model(&model.TgResource{}).Where("owner_id = ? AND warehouse_id IN ?", owner, ids).Select("warehouse_id, COUNT(*) AS resource_count, SUM(file_count) AS file_count, SUM(total_size) AS total_size").Group("warehouse_id").Scan(&stats).Error != nil {
		return nil, 0, errStorage
	}
	statuses := make(map[uint]string, len(receivers))
	for _, cfg := range receivers {
		statuses[cfg.BotRecordID] = cfg.Status
	}
	for i := range rows {
		r := &rows[i]
		r.ReceiverStatus = statuses[r.BotRecordID]
		if r.ReceiverStatus == "" {
			r.ReceiverStatus = "stopped"
		}
		for j := range groups {
			if r.BotRecordID == groups[j].BotRecordID && r.ChatID == groups[j].ChatID {
				r.Group = &groups[j]
				break
			}
		}
		for _, v := range stats {
			if v.WarehouseID == r.ID {
				r.ResourceCount, r.FileCount, r.TotalSize = v.ResourceCount, v.FileCount, v.TotalSize
				break
			}
		}
	}
	return rows, total, nil
}

// 脚本以 document 发送原件。列表和筛选共用类型判断，不改变 Telegram 实际发放方式。
const itemKind = `CASE
 WHEN i.kind <> 'document' THEN i.kind
 WHEN LOWER(i.mime_type) LIKE 'video/%' THEN 'video'
 WHEN LOWER(i.mime_type) LIKE 'image/%' THEN 'photo'
 WHEN LOWER(i.mime_type) LIKE 'audio/%' THEN 'audio'
 WHEN LOWER(i.file_name) LIKE '%.mp4' OR LOWER(i.file_name) LIKE '%.mov' OR LOWER(i.file_name) LIKE '%.mkv' OR LOWER(i.file_name) LIKE '%.webm' THEN 'video'
 WHEN LOWER(i.file_name) LIKE '%.jpg' OR LOWER(i.file_name) LIKE '%.jpeg' OR LOWER(i.file_name) LIKE '%.png' OR LOWER(i.file_name) LIKE '%.webp' OR LOWER(i.file_name) LIKE '%.gif' THEN 'photo'
 WHEN LOWER(i.file_name) LIKE '%.mp3' OR LOWER(i.file_name) LIKE '%.m4a' OR LOWER(i.file_name) LIKE '%.wav' OR LOWER(i.file_name) LIKE '%.flac' THEN 'audio'
 ELSE i.kind END`

// 一次取回当前页所含类型，不把文件名、正文或媒体信息带到列表中。
func (s *TgBotService) resourceKinds(ctx context.Context, owner uint, ids []uint) (map[uint][]string, error) {
	kinds := make(map[uint][]string, len(ids))
	if len(ids) == 0 {
		return kinds, nil
	}
	var rows []struct {
		ResourceID  uint
		DisplayKind string
	}
	err := s.db.WithContext(ctx).Table("telegram_resource_items i").
		Joins("JOIN telegram_resources r ON r.id = i.resource_id AND r.owner_id = i.owner_id AND r.bot_record_id = i.bot_record_id").
		Select("DISTINCT i.resource_id, "+itemKind+" AS display_kind").
		Where("i.owner_id = ? AND i.resource_id IN ?", owner, ids).Order("i.resource_id, display_kind").Scan(&rows).Error
	if err != nil {
		return nil, errStorage
	}
	for _, row := range rows {
		kinds[row.ResourceID] = append(kinds[row.ResourceID], row.DisplayKind)
	}
	return kinds, nil
}

const resourceFields = `telegram_resources.*, w.name AS warehouse_name,
 u.name AS uploader_name, u.username AS uploader_username, u.avatar AS uploader_avatar,
 (SELECT COUNT(*) FROM telegram_deliveries d WHERE d.resource_id = telegram_resources.id AND d.owner_id = telegram_resources.owner_id AND d.status = 'success') AS claims`

func (s *TgBotService) GetTgResourceList(ctx context.Context, owner uint, q request.TgFileSearch) ([]res.TgResourceInfo, int64, error) {
	db := fileQuery(s.db.WithContext(ctx), "telegram_resources", owner, q, "telegram_resources.title", "telegram_resources.description").Joins("JOIN telegram_warehouses w ON w.id = telegram_resources.warehouse_id AND w.owner_id = telegram_resources.owner_id").
		Joins("LEFT JOIN telegram_file_uploaders u ON u.owner_id = telegram_resources.owner_id AND u.bot_record_id = telegram_resources.bot_record_id AND u.user_id = telegram_resources.uploader_id")
	if q.Status != "" {
		db = db.Where("telegram_resources.status = ?", q.Status)
	}
	if q.ResourceID != 0 {
		db = db.Where("telegram_resources.id = ?", q.ResourceID)
	}
	if q.WarehouseID != 0 {
		db = db.Where("telegram_resources.warehouse_id = ?", q.WarehouseID)
	}
	if q.Kind != "" {
		db = db.Where("EXISTS (SELECT 1 FROM telegram_resource_items i WHERE i.resource_id = telegram_resources.id AND i.owner_id = telegram_resources.owner_id AND i.bot_record_id = telegram_resources.bot_record_id AND "+itemKind+" = ?)", q.Kind)
	}
	rows, total, err := filePage[res.TgResourceInfo](db, resourceFields, "telegram_resources.updated_at DESC, telegram_resources.id DESC", q)
	if err != nil {
		return nil, 0, err
	}
	ids := make([]uint, len(rows))
	for i := range rows {
		ids[i] = rows[i].ID
	}
	kinds, err := s.resourceKinds(ctx, owner, ids)
	if err != nil {
		return nil, 0, err
	}
	for i := range rows {
		rows[i].Kinds = kinds[rows[i].ID]
	}
	return rows, total, nil
}

func shareURL(username, code string) string {
	if !validUsername.MatchString(username) || code == "" {
		return ""
	}
	return "https://t.me/" + username + "?start=" + code
}

const shareFields = "telegram_shares.*, r.title AS resource_title, b.username AS username"

func shareQuery(db *gorm.DB, owner uint, q request.TgFileSearch) *gorm.DB {
	db = fileQuery(db, "telegram_shares", owner, q, "r.title", "telegram_shares.code").
		Joins("JOIN telegram_resources r ON r.id = telegram_shares.resource_id AND r.owner_id = telegram_shares.owner_id").
		Joins("JOIN telegram_bots b ON b.id = telegram_shares.bot_record_id AND b.owner_id = telegram_shares.owner_id")
	if q.ResourceID != 0 {
		db = db.Where("telegram_shares.resource_id = ?", q.ResourceID)
	}
	now := time.Now().UTC()
	switch q.Status {
	case "disabled":
		db = db.Where("telegram_shares.enabled = ?", false)
	case "expired":
		db = db.Where("telegram_shares.enabled = ? AND expires_at <= ?", true, now)
	case "enabled", "exhausted":
		db = db.Where("telegram_shares.enabled = ? AND (expires_at IS NULL OR expires_at > ?)", true, now)
		if q.Status == "enabled" {
			db = db.Where("(max_claims = 0 OR claims < max_claims)")
		} else {
			db = db.Where("max_claims > 0 AND claims >= max_claims")
		}
	}
	return db
}

func (s *TgBotService) GetTgShareList(ctx context.Context, owner uint, q request.TgFileSearch) ([]res.TgShareListItem, int64, error) {
	// 当前分享码下至少成功一次的用户。重置前的记录和失败重试不影响人数或领取配额。
	const fields = shareFields + `, (SELECT COUNT(DISTINCT d.user_id) FROM telegram_deliveries d
 WHERE d.owner_id = telegram_shares.owner_id AND d.bot_record_id = telegram_shares.bot_record_id
 AND d.share_id = telegram_shares.id AND d.resource_id = telegram_shares.resource_id
 AND d.link_code = telegram_shares.code AND d.status = 'success' AND d.user_id <> '') AS recipient_count`
	rows, total, err := filePage[res.TgShareListItem](shareQuery(s.db.WithContext(ctx), owner, q), fields, "telegram_shares.id DESC", q)
	if err != nil {
		return nil, 0, err
	}
	ids := make([]uint, len(rows))
	for i := range rows {
		ids[i] = rows[i].ResourceID
	}
	kinds, err := s.resourceKinds(ctx, owner, ids)
	if err != nil {
		return nil, 0, err
	}
	profiles := chatProfiles{}
	for _, row := range rows {
		profiles.add(row.BotRecordID, row.RequiredChatID)
	}
	if err := profiles.load(s.db.WithContext(ctx), owner); err != nil {
		return nil, 0, err
	}
	for i := range rows {
		rows[i].RequiredGroup = profiles[chatKey{rows[i].BotRecordID, rows[i].RequiredChatID}]
		rows[i].URL = shareURL(rows[i].Username, rows[i].Code)
		rows[i].Kinds = kinds[rows[i].ResourceID]
	}
	return rows, total, nil
}

func (s *TgBotService) GetTgDeliveryList(ctx context.Context, owner uint, q request.TgFileSearch) ([]res.TgDeliveryInfo, int64, error) {
	db := fileQuery(s.db.WithContext(ctx), "telegram_deliveries", owner, q, "r.title", "telegram_deliveries.user_id", "telegram_deliveries.link_code").Joins("LEFT JOIN telegram_resources r ON r.id = telegram_deliveries.resource_id AND r.owner_id = telegram_deliveries.owner_id")
	db = db.Where("telegram_deliveries.hidden_at IS NULL")
	// 先取每个用户在同一分享码下的最新任务，再筛选、计数和分页。重置链接后新旧码分开。
	db = db.Where(`NOT EXISTS (SELECT 1 FROM telegram_deliveries newer
		WHERE newer.owner_id = telegram_deliveries.owner_id
		AND newer.bot_record_id = telegram_deliveries.bot_record_id
		AND newer.share_id = telegram_deliveries.share_id
		AND newer.user_id = telegram_deliveries.user_id
		AND newer.link_code = telegram_deliveries.link_code
		AND (newer.created_at > telegram_deliveries.created_at OR
			(newer.created_at = telegram_deliveries.created_at AND newer.id > telegram_deliveries.id)))`)
	if q.Status != "" {
		db = db.Where("telegram_deliveries.status = ?", q.Status)
	}
	if q.ResourceID != 0 {
		db = db.Where("telegram_deliveries.resource_id = ?", q.ResourceID)
	}
	return filePage[res.TgDeliveryInfo](db, "telegram_deliveries.*, r.title AS resource_title, telegram_deliveries.link_code AS share_code", "telegram_deliveries.created_at DESC, telegram_deliveries.id DESC", q)
}

func (s *TgBotService) GetTgResource(ctx context.Context, owner, id uint) (res.TgResourceDetail, error) {
	var result res.TgResourceDetail
	q := request.TgFileSearch{ResourceID: id}
	q.Page, q.PageSize = 1, 1
	resources, _, err := s.GetTgResourceList(ctx, owner, q)
	if err != nil {
		return result, err
	}
	if len(resources) == 0 {
		return result, errMissing
	}
	result.Resource = resources[0]
	db := s.db.WithContext(ctx)
	if db.Where("resource_id = ? AND owner_id = ?", id, owner).Order("position, id").Find(&result.Items).Error != nil {
		return result, errStorage
	}
	if shareQuery(db, owner, q).Select(shareFields).Order("telegram_shares.id DESC").Find(&result.Shares).Error != nil {
		return result, errStorage
	}
	for i := range result.Shares {
		share := &result.Shares[i]
		share.URL = shareURL(share.Username, share.Code)
	}
	return result, nil
}

func (s *TgBotService) GetTgFileConfig(ctx context.Context, owner, id uint) (model.TgFileConfig, error) {
	var cfg model.TgFileConfig
	if _, err := s.findBot(ctx, owner, id); err != nil {
		return cfg, err
	}
	err := s.db.WithContext(ctx).Where("owner_id = ? AND bot_record_id = ?", owner, id).Take(&cfg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.TgFileConfig{OwnerID: owner, BotRecordID: id, Mode: "all", Status: "stopped", AdminIDs: []string{}}, nil
	}
	if err != nil {
		return cfg, errStorage
	}
	err = loadAdminProfiles(s.db.WithContext(ctx), &cfg)
	return cfg, err
}
