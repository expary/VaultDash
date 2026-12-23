package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"gorm.io/gorm"
)

func (s *TgBotService) findBot(ctx context.Context, owner, id uint) (model.TgBot, error) {
	var entry model.TgBot
	err := s.owned(ctx, owner).Where("id = ?", id).Take(&entry).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return entry, errMissing
	}
	if err != nil {
		return entry, errStorage
	}
	return entry, nil
}

// CheckTgBot only accepts a local record ID. Stored credentials never go to the browser.
func (s *TgBotService) CheckTgBot(ctx context.Context, owner, id uint) (model.TgBotHealth, error) {
	entry, err := s.findBot(ctx, owner, id)
	if err != nil {
		return model.TgBotHealth{}, err
	}
	result := s.syncProfile(ctx, &entry)
	now := time.Now().UTC()
	result.CheckedAt = &now
	// A slow response must never mark a replacement token valid or reorder the list.
	changes := map[string]any{"status": result.Status, "checked_at": now}
	if result.Status == "available" {
		changes["telegram_name"], changes["username"] = result.TelegramName, result.Username
		changes["profile_synced_at"] = result.ProfileSyncedAt
		changes["avatar_status"] = result.AvatarStatus
		changes["can_join_groups"], changes["group_privacy"] = result.CanJoinGroups, result.GroupPrivacy
		changes["supports_inline_queries"] = result.SupportsInlineQueries
		changes["has_main_web_app"], changes["can_connect_to_business"] = result.HasMainWebApp, result.CanConnectToBusiness
		changes["short_description"], changes["description"] = result.ShortDescription, result.Description
		changes["descriptions_current"] = result.DescriptionsCurrent
		if entry.AvatarKey != result.AvatarKey || len(entry.Avatar) != len(result.Avatar) {
			changes["avatar"], changes["avatar_key"] = result.Avatar, result.AvatarKey
		}
	}
	tx := s.owned(ctx, owner).Where("id = ? AND sealed_token = ?", id, entry.SealedToken).UpdateColumns(changes)
	if err := mutationResult(tx); err != nil {
		return model.TgBotHealth{}, err
	}
	return result, nil
}

type telegramUser struct {
	ID                      int64  `json:"id"`
	IsBot                   bool   `json:"is_bot"`
	FirstName               string `json:"first_name"`
	LastName                string `json:"last_name"`
	Username                string `json:"username"`
	CanJoinGroups           *bool  `json:"can_join_groups"`
	CanReadAllGroupMessages *bool  `json:"can_read_all_group_messages"`
	SupportsInlineQueries   *bool  `json:"supports_inline_queries"`
	HasMainWebApp           *bool  `json:"has_main_web_app"`
	CanConnectToBusiness    *bool  `json:"can_connect_to_business"`
}

var validUsername = regexp.MustCompile(`^[a-zA-Z0-9_]{1,64}$`)

func (s *TgBotService) syncProfile(ctx context.Context, entry *model.TgBot) model.TgBotHealth {
	result := entry.TgBotHealth
	result.Status = "unknown"
	id, raw, err := s.openToken(entry.SealedToken)
	defer clear(raw)
	if err != nil || id != entry.BotID {
		return result
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	token := string(raw)
	user, code := telegramCall[telegramUser](ctx, s.client, token, "getMe", nil)
	if code == http.StatusUnauthorized || code == http.StatusNotFound {
		result.Status = "invalid"
		return result
	}
	if code != http.StatusOK || !user.IsBot || strconv.FormatInt(user.ID, 10) != id {
		return result
	}
	result.Status = "available"
	name := strings.TrimSpace(user.FirstName + " " + user.LastName)
	if name == "" || tokenInText.MatchString(name) || len([]rune(name)) > 256 {
		return result
	}
	result.TelegramName = name
	result.Username = ""
	if validUsername.MatchString(user.Username) {
		result.Username = user.Username
	}
	now := time.Now().UTC()
	result.ProfileSyncedAt = &now
	result.CanJoinGroups, result.SupportsInlineQueries = user.CanJoinGroups, user.SupportsInlineQueries
	result.HasMainWebApp, result.CanConnectToBusiness = user.HasMainWebApp, user.CanConnectToBusiness
	result.GroupPrivacy = nil
	if user.CanReadAllGroupMessages != nil {
		privacy := !*user.CanReadAllGroupMessages
		result.GroupPrivacy = &privacy
	}
	// Independent metadata requests share one deadline. Only getMe decides token validity.
	var short, description *string
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		data, code := telegramCall[struct {
			Text *string `json:"short_description"`
		}](ctx, s.client, token, "getMyShortDescription", nil)
		if code == http.StatusOK && validDescription(data.Text, 120) {
			short = data.Text
		}
	}()
	go func() {
		defer wg.Done()
		data, code := telegramCall[struct {
			Text *string `json:"description"`
		}](ctx, s.client, token, "getMyDescription", nil)
		if code == http.StatusOK && validDescription(data.Text, 512) {
			description = data.Text
		}
	}()
	s.syncAvatar(ctx, token, user.ID, &result)
	wg.Wait()
	result.DescriptionsCurrent = short != nil && description != nil
	if short != nil {
		result.ShortDescription = short
	}
	if description != nil {
		result.Description = description
	}
	return result
}

func validDescription(text *string, limit int) bool {
	return text != nil && len([]rune(*text)) <= limit && !tokenInText.MatchString(*text)
}

// 预检和发送都可能被限流，调用方需要按 Telegram 指定的秒数重新调度。
type telegramRateLimit int

func (telegramRateLimit) Error() string { return "Telegram 限流，请稍后重试" }

// Only return decoded fields and confirmed API codes. URLs, raw transport errors
// and Telegram response bodies can contain the bot token and must not be logged.
func telegramCall[T any](ctx context.Context, client *http.Client, token, method string, params any) (T, int) {
	result, code, _ := fileCall[T](ctx, client, token, method, params)
	return result, code
}

// fileCall 同时提供 Telegram 的重试等待秒数，不暴露原始响应或含有密钥的 URL。
func fileCall[T any](ctx context.Context, client *http.Client, token, method string, params any) (T, int, int) {
	var zero T
	body, err := json.Marshal(params)
	if err != nil {
		return zero, 0, 0
	}
	if params == nil {
		body = []byte("{}")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, localBotEndpoint+"/bot"+token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return zero, 0, 0
	}
	req.Header.Set("Content-Type", "application/json")
	return telegramResponse[T](client, req, method)
}

func telegramResponse[T any](client *http.Client, req *http.Request, method string) (T, int, int) {
	var zero T
	res, err := client.Do(req)
	if err != nil {
		return zero, 0, 0
	}
	defer res.Body.Close()
	var data struct {
		OK         bool `json:"ok"`
		Parameters struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
		ErrorCode int `json:"error_code"`
		Result    T   `json:"result"`
	}
	limit := int64(64 << 10)
	if method == "getUpdates" {
		limit = 4 << 20
	}
	if json.NewDecoder(io.LimitReader(res.Body, limit)).Decode(&data) != nil {
		return zero, 0, 0
	}
	if res.StatusCode == http.StatusOK && data.OK {
		return data.Result, http.StatusOK, 0
	}
	if !data.OK && data.ErrorCode == res.StatusCode && res.StatusCode >= 400 {
		return zero, res.StatusCode, data.Parameters.RetryAfter
	}
	return zero, 0, 0
}
