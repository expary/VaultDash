package service

import (
	"context"
	"net/http"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
)

// Telegram exposes the public address and location rather than a chat privacy flag.
func (c groupChat) address() (string, string) {
	if validUsername.MatchString(c.Username) {
		return c.Username, "public"
	}
	for _, name := range c.ActiveUsernames {
		if validUsername.MatchString(name) {
			return name, "public"
		}
	}
	if c.Type == "supergroup" && c.Location != nil {
		return "", "public"
	}
	if c.Username != "" || len(c.ActiveUsernames) > 0 {
		return "", "unknown"
	}
	return "", "private"
}

// Only request the count and photo after Telegram confirms membership.
func (s *TgBotService) syncChatProfile(ctx context.Context, token string, chat groupChat, old model.TgBotGroup, group *model.TgBotGroup) {
	group.Username, group.Visibility = chat.address()
	group.MemberCount = old.MemberCount
	count, code := telegramCall[*int](ctx, s.client, token, "getChatMemberCount", map[string]int64{"chat_id": chat.ID})
	if code == http.StatusOK && count != nil && *count >= 0 {
		group.MemberCount = count
		group.CountCurrent = true
	}
	if chat.Photo == nil {
		group.AvatarStatus = "none"
		return
	}
	group.AvatarStatus = "unknown"
	group.Avatar, group.AvatarKey = old.Avatar, old.AvatarKey
	photo := chat.Photo
	if photo.Key == "" || len(photo.Key) > 256 || photo.ID == "" {
		return
	}
	if photo.Key == old.AvatarKey && len(old.Avatar) > 0 {
		group.AvatarStatus = "ready"
		return
	}
	if thumb := s.downloadAvatar(ctx, token, photo.ID); len(thumb) > 0 {
		group.Avatar, group.AvatarKey = thumb, photo.Key
		group.AvatarStatus = "ready"
	}
}
