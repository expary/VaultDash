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
	tgBotRes "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	groupReference = regexp.MustCompile(`^(-[1-9][0-9]{0,15}|@[A-Za-z0-9_]{1,32})$`)
	errChat        = errors.New("无法核验，请检查群聊或频道 ID、公开用户名，以及 Bot 是否已加入")
	errGroupBusy   = errors.New("Telegram 暂时无法核验群聊或频道，请稍后重试")
	errPolling     = errors.New("该 Bot 正在使用其他更新服务，请通过 ID 或公开用户名单独核验")
)

func (s *TgBotService) GetTgBotGroupList(ctx context.Context, owner, id uint) ([]model.TgBotGroup, error) {
	var groups []model.TgBotGroup
	var count int64
	if err := s.owned(ctx, owner).Where("id = ?", id).Count(&count).Error; err != nil {
		return nil, errStorage
	}
	if count == 0 {
		return nil, errMissing
	}
	if err := s.db.WithContext(ctx).Where("bot_record_id = ?", id).Order("verified_at DESC, chat_id").Find(&groups).Error; err != nil {
		return nil, errStorage
	}
	return groups, nil
}

func (s *TgBotService) VerifyTgBotGroup(ctx context.Context, owner, id uint, reference string) (tgBotRes.TgBotGroupResult, error) {
	reference = strings.TrimSpace(reference)
	if !groupReference.MatchString(reference) {
		return tgBotRes.TgBotGroupResult{}, errors.New("请输入群聊或频道的负数 ID 或 @用户名")
	}
	var chat any = reference
	if reference[0] == '-' {
		n, err := strconv.ParseInt(reference, 10, 64)
		if err != nil || n <= -(1<<52) {
			return tgBotRes.TgBotGroupResult{}, errors.New("群聊或频道 ID 超出有效范围")
		}
		chat = n
	}
	return s.syncGroups(ctx, owner, id, chat)
}

// SyncTgBotGroups runs once on demand. Never acknowledge updates, change filters, or modify a webhook.
func (s *TgBotService) SyncTgBotGroups(ctx context.Context, owner, id uint) (tgBotRes.TgBotGroupResult, error) {
	return s.syncGroups(ctx, owner, id, nil)
}

func (s *TgBotService) syncGroups(ctx context.Context, owner, id uint, reference any) (tgBotRes.TgBotGroupResult, error) {
	var result tgBotRes.TgBotGroupResult
	entry, err := s.findBot(ctx, owner, id)
	if err != nil {
		return result, err
	}
	botID, raw, err := s.openToken(entry.SealedToken)
	defer clear(raw)
	userID, parseErr := strconv.ParseInt(botID, 10, 64)
	if err != nil || parseErr != nil || botID != entry.BotID {
		return result, errToken
	}
	token := string(raw)
	remote, cancel := context.WithTimeout(ctx, 16*time.Second)
	defer cancel()
	targets := []any{reference}
	groups, err := s.GetTgBotGroupList(ctx, owner, id)
	if err != nil {
		return result, err
	}
	previous := make(map[string]model.TgBotGroup, len(groups))
	for _, group := range groups {
		previous[group.ChatID] = group
	}
	seen := make(map[int64]bool)
	add := func(n int64) {
		if n < 0 && !seen[n] {
			seen[n] = true
			targets = append(targets, n)
		}
	}
	if reference == nil {
		var pending []int64
		// 已由文件管理接收更新时，复用该接收器发现的群组，避免打断长轮询。
		var receivers int64
		if s.db.WithContext(ctx).Model(&model.TgFileConfig{}).Where("active_bot_id = ?", entry.BotID).Count(&receivers).Error != nil {
			return result, errStorage
		}
		if receivers == 0 {
			pending, result.Discovery = s.pendingGroupIDs(remote, token)
		} else {
			result.Discovery = "ready"
		}
		targets = nil
		for _, n := range pending {
			add(n)
		}
		// CheckTgBot known groups even when another service owns the webhook.
		for _, g := range groups {
			n, _ := strconv.ParseInt(g.ChatID, 10, 64)
			add(n)
		}
		if len(targets) == 0 {
			result.Groups = groups
			return result, nil
		}
	}
	var joined []model.TgBotGroup
	var left []string
	counts := make(map[string]memberCountSample)
	// 优先复核已知聊天。关联的频道或讨论组只补查一层，必须单独确认 Bot 身份。
	initial := len(targets)
	for i := 0; i < len(targets); i++ {
		group, chat, err := s.membership(remote, token, userID, targets[i])
		if err != nil {
			if reference != nil {
				return result, err
			}
			if i >= initial && errors.Is(err, errChat) {
				continue // Bot 可能只加入了关联双方中的一个。
			}
			if !errors.Is(err, errChat) {
				result.Unconfirmed += len(targets) - i
				break
			}
			result.Unconfirmed++
			continue
		}
		if group.Role == "" {
			if i < initial {
				left = append(left, group.ChatID)
			}
			continue
		}
		if reference == nil && i < initial && (group.Type == "supergroup" || group.Type == "channel") {
			add(chat.LinkedChatID)
		}
		group.BotRecordID = id
		counts[group.ChatID] = s.readMemberCount(remote, token, chat.ID)
		s.syncChatProfile(remote, token, chat, previous[group.ChatID], &group)
		group.VerifiedAt = time.Now().UTC()
		joined = append(joined, group)
	}
	result.Verified, result.Left = len(joined), len(left)
	// Keep the ownership and token checks in the write transaction. No network I/O holds a DB lock.
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current model.TgBot
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ? AND owner_id = ? AND sealed_token = ?", id, owner, entry.SealedToken).Take(&current).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errMissing
		}
		if err != nil {
			return errStorage
		}
		if len(left) > 0 && tx.Where("bot_record_id = ? AND chat_id IN ?", id, left).Delete(&model.TgBotGroup{}).Error != nil {
			return errStorage
		}
		if len(joined) > 0 && saveVerifiedGroups(tx, id, joined, counts) != nil {
			return errStorage
		}
		invalid := slices.Clone(left)
		for _, g := range joined {
			if g.Visibility != "private" || g.Type == "channel" || (g.Role != "administrator" && g.Role != "creator") {
				invalid = append(invalid, g.ChatID)
			}
		}
		return disableFileWarehouses(tx, owner, id, invalid)
	})
	if err != nil {
		if errors.Is(err, errMissing) {
			return result, errMissing
		}
		return result, errStorage
	}
	result.Groups, err = s.GetTgBotGroupList(ctx, owner, id)
	return result, err
}

// 与看板同步一样先锁 Bot，再按聊天 ID 锁定当前记录。批量核验耗时较长，不能回写请求前的缓存。
func saveVerifiedGroups(tx *gorm.DB, bot uint, groups []model.TgBotGroup, counts map[string]memberCountSample) error {
	slices.SortFunc(groups, func(a, b model.TgBotGroup) int { return strings.Compare(a.ChatID, b.ChatID) })
	ids := make([]string, len(groups))
	for i := range groups {
		ids[i] = groups[i].ChatID
	}
	var rows []model.TgBotGroup
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("chat_id, member_count, count_current, count_at, verified_at").
		Where("bot_record_id = ? AND chat_id IN ?", bot, ids).Order("chat_id").Find(&rows).Error; err != nil {
		return err
	}
	current := make(map[string]model.TgBotGroup, len(rows))
	for _, g := range rows {
		current[g.ChatID] = g
	}
	for i, chat := range ids {
		counts[chat].merge(current[chat], &groups[i])
	}
	return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&groups).Error
}

type groupChat struct {
	LinkedChatID int64 `json:"linked_chat_id"`
	Photo        *struct {
		ID  string `json:"small_file_id"`
		Key string `json:"small_file_unique_id"`
	} `json:"photo"`
	ActiveUsernames []string        `json:"active_usernames"`
	Location        *struct{}       `json:"location"`
	Permissions     json.RawMessage `json:"permissions"`
	ID              int64           `json:"id"`
	Type            string          `json:"type"`
	Title           string          `json:"title"`
	Username        string          `json:"username"`
}

func (c groupChat) isSupportedChat() bool {
	return c.ID < 0 && (c.Type == "supergroup" || c.Type == "group" || c.Type == "channel")
}

type groupMember struct {
	Anonymous *bool  `json:"is_anonymous"`
	Status    string `json:"status"`
	IsMember  *bool  `json:"is_member"`
	User      struct {
		ID int64 `json:"id"`
	} `json:"user"`
}

// Only a confirmed non-member may remove a cached group. Timeouts and permission errors leave it intact.
func (s *TgBotService) membership(ctx context.Context, token string, botID int64, target any) (model.TgBotGroup, groupChat, error) {
	var group model.TgBotGroup
	chat, code := telegramCall[groupChat](ctx, s.client, token, "getChat", map[string]any{"chat_id": target})
	if code != http.StatusOK {
		return group, chat, groupError(code)
	}
	if n, ok := target.(int64); ok && n != chat.ID {
		return group, chat, errChat
	}
	if !chat.isSupportedChat() || chat.Title == "" || len([]rune(chat.Title)) > 256 || tokenInText.MatchString(chat.Title) {
		return group, chat, errChat
	}
	raw, code := telegramCall[json.RawMessage](ctx, s.client, token, "getChatMember", map[string]int64{"chat_id": chat.ID, "user_id": botID})
	if code != http.StatusOK {
		return group, chat, groupError(code)
	}
	var member groupMember
	if json.Unmarshal(raw, &member) != nil || member.User.ID != botID {
		return group, chat, errChat
	}
	group.ChatID = strconv.FormatInt(chat.ID, 10)
	switch member.Status {
	case "creator", "administrator", "member":
	case "restricted":
		if member.IsMember == nil {
			return group, chat, errChat
		}
		if !*member.IsMember {
			return group, chat, nil
		}
	case "left", "kicked":
		return group, chat, nil
	default:
		return group, chat, errChat
	}
	group.Type, group.Title, group.Role = chat.Type, chat.Title, member.Status
	group.Permissions = groupPermissions(chat, member.Status, raw)
	if member.Status == "administrator" || member.Status == "creator" {
		group.Anonymous = member.Anonymous
	}
	return group, chat, nil
}

func groupError(code int) error {
	switch code {
	case http.StatusUnauthorized, http.StatusNotFound:
		return errors.New("Telegram 未接受此 Token，请重新检测 Bot")
	case http.StatusConflict:
		return errPolling
	case http.StatusBadRequest, http.StatusForbidden:
		return errChat
	default:
		return errGroupBusy
	}
}

// Decode chat metadata only. Never return or persist update contents or sender information.
type chatEvent struct {
	ID    int64     `json:"message_id"`
	Date  int64     `json:"date"`
	Album string    `json:"media_group_id"`
	Chat  groupChat `json:"chat"`
}
type pendingUpdate struct {
	ChannelPost   chatEvent `json:"channel_post"`
	EditedPost    chatEvent `json:"edited_channel_post"`
	ReactionCount chatEvent `json:"message_reaction_count"`
	Boost         chatEvent `json:"chat_boost"`
	RemovedBoost  chatEvent `json:"removed_chat_boost"`
	Membership    chatEvent `json:"my_chat_member"`
	Message       chatEvent `json:"message"`
	Edited        chatEvent `json:"edited_message"`
	Member        chatEvent `json:"chat_member"`
	JoinRequest   chatEvent `json:"chat_join_request"`
	Reaction      chatEvent `json:"message_reaction"`
	Callback      struct {
		Message chatEvent `json:"message"`
	} `json:"callback_query"`
}

// Refresh only when Telegram reports a backlog. A webhook always owns its own updates.
func (s *TgBotService) pendingGroupIDs(ctx context.Context, token string) ([]int64, string) {
	hook, code := telegramCall[struct {
		URL     *string  `json:"url"`
		Pending *int     `json:"pending_update_count"`
		Allowed []string `json:"allowed_updates"`
	}](ctx, s.client, token, "getWebhookInfo", nil)
	if code != http.StatusOK || hook.URL == nil {
		return nil, "unavailable"
	}
	if *hook.URL != "" {
		return nil, "webhook"
	}
	if hook.Pending == nil {
		return nil, "unavailable"
	}
	status := "ready"
	if len(hook.Allowed) > 0 && !slices.Contains(hook.Allowed, "my_chat_member") {
		status = "filtered"
	}
	if *hook.Pending == 0 {
		return nil, status
	}
	updates, code := telegramCall[[]pendingUpdate](ctx, s.client, token, "getUpdates", map[string]int{"timeout": 0, "limit": 100})
	if code == http.StatusConflict {
		return nil, "conflict"
	}
	if code != http.StatusOK || updates == nil {
		return nil, "unavailable"
	}
	if *hook.Pending > 100 {
		status = "backlog"
	}
	var targets []int64
	// Prefer new invitations over older activity when a large backlog needs verification.
	for i := len(updates) - 1; i >= 0; i-- {
		u := updates[i]
		for _, event := range []chatEvent{u.Membership, u.ChannelPost, u.EditedPost, u.Message, u.Edited, u.Member, u.JoinRequest, u.Reaction, u.ReactionCount, u.Boost, u.RemovedBoost, u.Callback.Message} {
			if c := event.Chat; c.isSupportedChat() {
				targets = append(targets, c.ID)
			}
		}
	}
	return targets, status
}
