package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	errPublishConfig       = errors.New("分类、目标或模板无效，请检查所属 Bot 和订阅设置")
	errPublishWarehouse    = errors.New("仓库群不能作为发布目标或频道讨论组")
	errPublishUsed         = errors.New("仍有关联订阅、已保存的分类或未结束的任务，请先解除关联")
	errPublishLinked       = errors.New("请在频道绑定讨论组，并确认 Bot 可访问该讨论组")
	errPublishRights       = errors.New("请检查 Bot 在目标的发帖、发送图片与视频权限，以及在频道讨论组的发言权限")
	errPublishPrivacy      = errors.New("请将 Bot 设为讨论组管理员，或关闭群组隐私模式并授予相应的图片或视频发送权限")
	errPublishReceiver     = errors.New("请先启用该 Bot 的文件接收器并等待运行正常")
	errPublishChanged      = errors.New("发布内容、规则或目标已变更，请重新预览")
	errPublishConflict     = errors.New("该名称、目标或订阅已存在")
	publishCategoryPattern = regexp.MustCompile(`^[\p{L}\p{N}_-]{1,32}$`)
	publishVariable        = regexp.MustCompile(`\{[^{}]*\}`)
)

func publishScope(db *gorm.DB, owner, bot uint) *gorm.DB {
	return db.Where("owner_id = ? AND bot_record_id = ?", owner, bot)
}

// 对同一 Bot 的配置变更和人工确认串行化。外部核验一律在事务外完成。
func (s *TgBotService) publishChange(ctx context.Context, owner, bot uint, fn func(*gorm.DB) error) error {
	return fileTransaction(s.db.WithContext(ctx), func(tx *gorm.DB) error {
		var b model.TgBot
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ? AND owner_id = ?", bot, owner).Take(&b).Error; err != nil {
			return fileResult(err)
		}
		return fn(tx)
	})
}

func savePublishConfig(tx *gorm.DB, owner, bot, id uint, row any, unique string, value any, fields ...string) error {
	var count int64
	if publishScope(tx.Model(row), owner, bot).Where(unique+" = ? AND id <> ?", value, id).Count(&count).Error != nil {
		return errStorage
	}
	if count > 0 {
		return errPublishConflict
	}
	if id == 0 {
		return fileResult(tx.Create(row).Error)
	}
	return mutationResult(publishScope(tx.Model(row), owner, bot).Where("id = ?", id).Select(append(fields, "UpdatedAt")).Updates(row))
}

func (s *TgBotService) SaveTgPublishCategory(ctx context.Context, owner uint, in request.TgPublishCategoryReq) error {
	name := strings.TrimSpace(in.Name)
	if !publishCategoryPattern.MatchString(name) {
		return errors.New("分类名仅支持 1 至 32 个文字、数字、下划线或短横线")
	}
	return s.publishChange(ctx, owner, in.BotRecordID, func(tx *gorm.DB) error {
		row := model.TgPublishCategory{OwnerID: owner, BotRecordID: in.BotRecordID, Name: name}
		return savePublishConfig(tx, owner, in.BotRecordID, in.ID, &row, "name", name, "Name")
	})
}

func (s *TgBotService) SaveTgPublishTemplate(ctx context.Context, owner uint, in request.TgPublishTemplateReq) error {
	in.Name, in.Body = strings.TrimSpace(in.Name), strings.TrimSpace(in.Body)
	if in.Name == "" || in.Body == "" || tokenInText.MatchString(in.Body+" "+in.Name) || in.PhotoCount < 1 || in.PhotoCount > 10 || in.VideoLimit < 0 || in.VideoLimit > 1000 || in.IntervalSeconds < 1 || in.IntervalSeconds > 3600 || (in.Mode != "media" && in.Mode != "video" && in.Mode != "link" && in.Mode != "comment") {
		return errPublishConfig
	}
	if in.Mode == "comment" {
		in.CommentKeyword = strings.TrimSpace(in.CommentKeyword)
		if !publishCategoryPattern.MatchString(in.CommentKeyword) || strings.Contains(in.Body, "{链接}") {
			return errors.New("评论关键词须为 1 至 32 个文字、数字、下划线或短横线，主帖不能包含 {链接}")
		}
	} else {
		in.CommentKeyword = ""
	}
	if in.Mode == "link" && !strings.Contains(in.Body, "{链接}") {
		return errors.New("链接模板必须包含 {链接}")
	}
	for _, v := range publishVariable.FindAllString(in.Body, -1) {
		switch v {
		case "{标题}", "{纯标题}", "{描述}", "{分类}", "{视频数}", "{大小}", "{链接}", "{主图数}", "{回复图片数}":
		default:
			return errors.New("模板含有不支持的变量")
		}
	}
	return s.publishChange(ctx, owner, in.BotRecordID, func(tx *gorm.DB) error {
		row := model.TgPublishTemplate{OwnerID: owner, BotRecordID: in.BotRecordID, Name: in.Name, Body: in.Body, CommentKeyword: in.CommentKeyword, PhotoCount: in.PhotoCount, Mode: in.Mode, VideoLimit: in.VideoLimit, Protect: in.Protect, IntervalSeconds: in.IntervalSeconds}
		return savePublishConfig(tx, owner, in.BotRecordID, in.ID, &row, "name", in.Name, "Name", "Body", "CommentKeyword", "PhotoCount", "Mode", "VideoLimit", "Protect", "IntervalSeconds")
	})
}

// 固定宽度的北京时间按字符串排序即可，空计划沿用原有的自动发布方式。
func normalizePublishSchedule(slots []model.TgPublishSlot) ([]model.TgPublishSlot, error) {
	if len(slots) > 24 {
		return nil, errors.New("每天最多设置 24 个发布时间")
	}
	sorted := make([]model.TgPublishSlot, len(slots))
	copy(sorted, slots)
	slices.SortFunc(sorted, func(a, b model.TgPublishSlot) int { return strings.Compare(a.Time, b.Time) })
	for i, slot := range sorted {
		if _, err := time.Parse("15:04", slot.Time); err != nil || len(slot.Time) != 5 {
			return nil, errors.New("发布时间须为北京时间 HH:mm，范围为 00:00 至 23:59")
		}
		if i > 0 && sorted[i-1].Time == slot.Time {
			return nil, errors.New("同一目标的发布时间不能重复")
		}
		if slot.Count < 1 || slot.Count > 1000 {
			return nil, errors.New("每个发布时间的主帖数须为 1 至 1000")
		}
	}
	return sorted, nil
}

func (s *TgBotService) SaveTgPublishRule(ctx context.Context, owner uint, in request.TgPublishRuleReq) error {
	if !in.Automatic {
		in.Schedule = nil
	}
	schedule, err := normalizePublishSchedule(in.Schedule)
	if err != nil {
		return err
	}
	return s.publishChange(ctx, owner, in.BotRecordID, func(tx *gorm.DB) error {
		var n int64
		check := func(row any, ids []uint) bool {
			return len(ids) > 0 && publishScope(tx.Model(row), owner, in.BotRecordID).Where("id IN ?", ids).Count(&n).Error == nil && int(n) == len(ids)
		}
		if in.AllCategories {
			in.CategoryIDs = []uint{}
		} else if len(in.CategoryIDs) > 100 || !check(&model.TgPublishCategory{}, in.CategoryIDs) {
			return errPublishConfig
		}
		var target model.TgPublishTarget
		var template model.TgPublishTemplate
		if publishScope(tx, owner, in.BotRecordID).Select("discussion_id").Where("id = ?", in.TargetID).Take(&target).Error != nil ||
			publishScope(tx, owner, in.BotRecordID).Select("mode").Where("id = ?", in.TemplateID).Take(&template).Error != nil {
			return errPublishConfig
		}
		if template.Mode == "comment" && target.DiscussionID == "" {
			return errPublishLinked
		}
		if in.ID != 0 && publishScope(tx.Model(&model.TgPublishRule{}), owner, in.BotRecordID).Where("id = ? AND target_id = ?", in.ID, in.TargetID).Count(&n).Error != nil {
			return errStorage
		}
		if in.ID != 0 && n != 1 {
			return errPublishConfig
		}
		slices.Sort(in.CategoryIDs)
		row := model.TgPublishRule{
			OwnerID: owner, BotRecordID: in.BotRecordID, TargetID: in.TargetID, TemplateID: in.TemplateID,
			CategoryIDs: in.CategoryIDs, AllCategories: in.AllCategories, Enabled: in.Enabled, Automatic: in.Automatic, Schedule: schedule,
		}
		return savePublishConfig(tx, owner, in.BotRecordID, in.ID, &row, "target_id", in.TargetID, "TemplateID", "CategoryIDs", "AllCategories", "Enabled", "Automatic", "Schedule")
	})
}

// 预检和发送都可能被限流，保留 Telegram 指定的重试秒数。
type publishRateLimit int

func (publishRateLimit) Error() string { return "Telegram 限流，请稍后重试" }

// 绑定普通群时要能发主帖图片，绑定讨论组时至少要能回复一种媒体。
// 投递前按尚未发出的内容复核，避免主帖发出后才发现评论区缺少相应权限。
func canPublishMedia(rights map[string]bool, discussion bool, task *model.TgPublishTask) bool {
	if task == nil {
		return rights["can_send_photos"] || discussion && rights["can_send_videos"]
	}
	photos := !discussion && task.PostID == 0 || task.SentPhotos < len(task.ReplyPhotoIDs)
	videos := task.SentVideos < len(task.VideoIDs)
	return (!photos || rights["can_send_photos"]) && (!videos || rights["can_send_videos"])
}

func (s *TgBotService) checkPublishChat(ctx context.Context, token string, botID, id int64, discussion bool, task *model.TgPublishTask) (groupChat, error) {
	c, code, retry := fileCall[groupChat](ctx, s.client, token, "getChat", map[string]int64{"chat_id": id})
	if code == http.StatusTooManyRequests {
		return c, publishRateLimit(retry)
	}
	if code != http.StatusOK || c.ID != id || !c.isSupportedChat() || c.Title == "" || len([]rune(c.Title)) > 256 || tokenInText.MatchString(c.Title) {
		return c, errChat
	}
	raw, code, retry := fileCall[json.RawMessage](ctx, s.client, token, "getChatMember", map[string]int64{"chat_id": id, "user_id": botID})
	if code == http.StatusTooManyRequests {
		return c, publishRateLimit(retry)
	}
	var member groupMember
	if code != http.StatusOK || json.Unmarshal(raw, &member) != nil || member.User.ID != botID {
		return c, errPublishRights
	}
	admin := member.Status == "creator" || member.Status == "administrator"
	rights := groupPermissions(c, member.Status, raw)
	if discussion && c.Type != "supergroup" {
		return c, errPublishLinked
	}
	switch {
	case c.Type == "channel":
		if !admin || !rights["can_post_messages"] {
			return c, errPublishRights
		}
	case !admin:
		allowed := member.Status == "member" || member.Status == "restricted" && member.IsMember != nil && *member.IsMember
		if !allowed || !canPublishMedia(rights, discussion, task) {
			return c, errPublishRights
		}
		if discussion {
			me, status, retry := fileCall[telegramUser](ctx, s.client, token, "getMe", nil)
			if status == http.StatusTooManyRequests {
				return c, publishRateLimit(retry)
			}
			if status != http.StatusOK || me.ID != botID || !me.IsBot || me.CanReadAllGroupMessages == nil || !*me.CanReadAllGroupMessages {
				return c, errPublishPrivacy
			}
		}
	}
	return c, nil
}

func checkPublishWarehouse(db *gorm.DB, target model.TgPublishTarget) error {
	var n int64
	if db.Model(&model.TgWarehouse{}).Where("chat_id IN ?", []string{target.ChatID, target.DiscussionID}).Count(&n).Error != nil {
		return errStorage
	}
	if n != 0 {
		return errPublishWarehouse
	}
	return nil
}

func (s *TgBotService) inspectPublishTarget(ctx context.Context, bot model.TgBot, token, chatID string) (model.TgPublishTarget, error) {
	return s.inspectPublishTargetForTask(ctx, bot, token, chatID, nil)
}

func (s *TgBotService) inspectPublishTargetForTask(ctx context.Context, bot model.TgBot, token, chatID string, task *model.TgPublishTask) (model.TgPublishTarget, error) {
	t := model.TgPublishTarget{OwnerID: bot.OwnerID, BotRecordID: bot.ID, ChatID: chatID}
	id, e := strconv.ParseInt(chatID, 10, 64)
	userID, e2 := strconv.ParseInt(bot.BotID, 10, 64)
	if e != nil || id >= 0 || strconv.FormatInt(id, 10) != chatID || e2 != nil || userID <= 0 {
		return t, errChat
	}
	c, err := s.checkPublishChat(ctx, token, userID, id, false, task)
	if err != nil {
		return t, err
	}
	t.Title, t.Type = c.Title, c.Type
	if c.Type == "channel" {
		if c.LinkedChatID >= 0 || c.LinkedChatID == id {
			return t, errPublishLinked
		}
		d, err := s.checkPublishChat(ctx, token, userID, c.LinkedChatID, true, task)
		if err != nil {
			return t, err
		}
		if d.LinkedChatID != id {
			return t, errPublishLinked
		}
		t.DiscussionTitle, t.DiscussionID = d.Title, strconv.FormatInt(d.ID, 10)
	}
	return t, checkPublishWarehouse(s.db.WithContext(ctx), t)
}

func (s *TgBotService) SaveTgPublishTarget(ctx context.Context, owner uint, in request.TgPublishTargetReq) error {
	bot, err := s.findBot(ctx, owner, in.BotRecordID)
	if err != nil {
		return err
	}
	db := s.db.WithContext(ctx)
	if in.ID != 0 && !in.Enabled { // 即使已退群/失去权限也允许停用。
		return mutationResult(publishScope(db.Model(&model.TgPublishTarget{}), owner, bot.ID).Where("id = ? AND chat_id = ?", in.ID, in.ChatID).Update("enabled", false))
	}
	var n int64
	if db.Model(&model.TgBotGroup{}).Where("bot_record_id = ? AND chat_id = ?", bot.ID, in.ChatID).Count(&n).Error != nil {
		return errStorage
	}
	if n == 0 {
		return errors.New("请先在 Bot 管理核验该群组或频道")
	}
	id, raw, err := s.openToken(bot.SealedToken)
	defer clear(raw)
	if err != nil || id != bot.BotID {
		return errToken
	}
	remote, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	started := time.Now().UTC()
	t, err := s.inspectPublishTarget(remote, bot, string(raw), in.ChatID)
	if err != nil {
		return err
	}
	t.Enabled = in.Enabled
	return s.publishChange(ctx, owner, bot.ID, func(tx *gorm.DB) error {
		if in.ID != 0 {
			var old model.TgPublishTarget
			if err := publishScope(tx, owner, bot.ID).Where("id = ? AND chat_id = ?", in.ID, in.ChatID).Take(&old).Error; err != nil {
				return fileResult(err)
			}
		}
		if err := checkPublishWarehouse(tx, t); err != nil {
			return err
		}
		if err := savePublishConfig(tx, owner, bot.ID, in.ID, &t, "chat_id", t.ChatID, "Title", "Type", "DiscussionID", "DiscussionTitle", "Enabled"); err != nil {
			return err
		}
		// 刚核验的聊天可能已改名。只更新已有记录，保留同时进行的群聊同步取得的较新资料。
		for chat, title := range map[string]string{t.ChatID: t.Title, t.DiscussionID: t.DiscussionTitle} {
			if chat != "" && tx.Model(&model.TgBotGroup{}).Where("bot_record_id = ? AND chat_id = ? AND verified_at <= ? AND title <> ?", bot.ID, chat, started, title).UpdateColumn("title", title).Error != nil {
				return errStorage
			}
		}
		return nil
	})
}

// 依赖检查只读取本人当前 Bot。历史记录通过任务快照独立保留。
func (s *TgBotService) deletePublishConfig(ctx context.Context, owner, id uint, table any, field string) error {
	var bot uint
	if err := s.db.WithContext(ctx).Model(table).Where("owner_id = ? AND id = ?", owner, id).Select("bot_record_id").Take(&bot).Error; err != nil {
		return fileResult(err)
	}
	return s.publishChange(ctx, owner, bot, func(tx *gorm.DB) error {
		if field == "category_ids" {
			var rules []model.TgPublishRule
			var selections []model.TgPublishSelection
			if publishScope(tx, owner, bot).Select("category_ids").Find(&rules).Error != nil || publishScope(tx, owner, bot).Select("category_ids").Find(&selections).Error != nil {
				return errStorage
			}
			for _, r := range rules {
				if slices.Contains(r.CategoryIDs, id) {
					return errPublishUsed
				}
			}
			for _, r := range selections {
				if slices.Contains(r.CategoryIDs, id) {
					return errPublishUsed
				}
			}
		} else {
			var n int64
			if field != "rule_id" {
				if publishScope(tx.Model(&model.TgPublishRule{}), owner, bot).Where(field+" = ?", id).Count(&n).Error != nil {
					return errStorage
				}
				if n != 0 {
					return errPublishUsed
				}
			}
			if publishScope(tx.Model(&model.TgPublishTask{}), owner, bot).Where(field+" = ? AND status NOT IN ?", id, []string{"cancelled", "success"}).Count(&n).Error != nil {
				return errStorage
			}
			if n != 0 {
				return errPublishUsed
			}
		}
		return mutationResult(publishScope(tx, owner, bot).Where("id = ?", id).Delete(table))
	})
}
func (s *TgBotService) DeleteTgPublishCategory(ctx context.Context, owner, id uint) error {
	return s.deletePublishConfig(ctx, owner, id, &model.TgPublishCategory{}, "category_ids")
}

func (s *TgBotService) DeleteTgPublishTarget(ctx context.Context, owner, id uint) error {
	return s.deletePublishConfig(ctx, owner, id, &model.TgPublishTarget{}, "target_id")
}

func (s *TgBotService) DeleteTgPublishTemplate(ctx context.Context, owner, id uint) error {
	return s.deletePublishConfig(ctx, owner, id, &model.TgPublishTemplate{}, "template_id")
}

func (s *TgBotService) DeleteTgPublishRule(ctx context.Context, owner, id uint) error {
	return s.deletePublishConfig(ctx, owner, id, &model.TgPublishRule{}, "rule_id")
}
