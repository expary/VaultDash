package service

import (
	"context"
	"net/http"
	"time"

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

type memberCountSample struct {
	value *int
	at    time.Time
}

func (s *TgBotService) readMemberCount(ctx context.Context, token string, chat int64) memberCountSample {
	count, code := telegramCall[*int](ctx, s.client, token, "getChatMemberCount", map[string]int64{"chat_id": chat})
	if code != http.StatusOK || (count != nil && *count < 0) {
		count = nil
	}
	return memberCountSample{value: count, at: time.Now().UTC()}
}

// 旧数据没有独立的成功时间，仅在当时确实读取过人数时沿用身份核验时间。
func memberCountAt(g model.TgBotGroup) *time.Time {
	if g.CountAt == nil && g.CountCurrent && g.MemberCount != nil && !g.VerifiedAt.IsZero() {
		at := g.VerifiedAt
		return &at
	}
	return g.CountAt
}

// 网络请求完成后再锁定并读取当前记录。失败沿用最近的成功值，较早的结果不能覆盖较新的采集。
func (sample memberCountSample) merge(current model.TgBotGroup, out *model.TgBotGroup) {
	out.MemberCount, out.CountAt = current.MemberCount, memberCountAt(current)
	if out.CountAt != nil && out.CountAt.After(sample.at) {
		out.CountCurrent = current.CountCurrent
		return
	}
	out.CountCurrent = sample.value != nil
	if out.CountCurrent {
		out.MemberCount, out.CountAt = sample.value, &sample.at
	}
}

func (s *TgBotService) syncChatProfile(ctx context.Context, token string, chat groupChat, old model.TgBotGroup, group *model.TgBotGroup) {
	group.Username, group.Visibility = chat.address()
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
