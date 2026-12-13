package service

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"golang.org/x/image/draw"
)

const avatarSize = 160
const maxAvatarBytes = 1 << 20

var telegramFilePath = regexp.MustCompile(`^[a-zA-Z0-9_/-]+\.[a-zA-Z0-9]+$`)

type photoSize struct {
	ID     string `json:"file_id"`
	Key    string `json:"file_unique_id"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Size   int    `json:"file_size"`
}
type userPhotos struct {
	Photos [][]photoSize `json:"photos"`
}
type telegramFile struct {
	Path string `json:"file_path"`
	Size int    `json:"file_size"`
}

// Avatar failures are independent of getMe. Keep a cached photo on transient
// failures, and clear it only when Telegram confirms there is no photo.
func (s *TgBotService) syncAvatar(ctx context.Context, token string, id int64, profile *model.TgBotHealth) {
	profile.AvatarStatus = "unknown"
	photos, code := telegramCall[userPhotos](ctx, s.client, token, "getUserProfilePhotos", map[string]any{"user_id": id, "limit": 1})
	if code != http.StatusOK || photos.Photos == nil {
		return
	}
	if len(photos.Photos) == 0 {
		profile.Avatar, profile.AvatarKey, profile.AvatarStatus = nil, "", "none"
		return
	}
	// Prefer the smallest version at least as wide as the thumbnail.
	var best photoSize
	for _, p := range photos.Photos[0] {
		if p.ID == "" || p.Key == "" || len(p.Key) > 256 || p.Size > maxAvatarBytes || min(p.Width, p.Height) <= 0 || max(p.Width, p.Height) > 1024 {
			continue
		}
		if best.Width == 0 || (best.Width < avatarSize && p.Width > best.Width) || (p.Width >= avatarSize && p.Width < best.Width) {
			best = p
		}
	}
	if best.ID == "" {
		return
	}
	if best.Key == profile.AvatarKey && len(profile.Avatar) > 0 {
		profile.AvatarStatus = "ready"
		return
	}
	if thumb := s.downloadAvatar(ctx, token, best.ID); len(thumb) > 0 {
		profile.Avatar, profile.AvatarKey, profile.AvatarStatus = thumb, best.Key, "ready"
	}
}

func (s *TgBotService) downloadAvatar(ctx context.Context, token, fileID string) []byte {
	file, code := telegramCall[telegramFile](ctx, s.client, token, "getFile", map[string]string{"file_id": fileID})
	if code != http.StatusOK || file.Size > maxAvatarBytes {
		return nil
	}
	if botEndpoint(ctx) == localBotEndpoint {
		return localAvatar(token, file.Path)
	}
	if !telegramFilePath.MatchString(file.Path) || strings.HasPrefix(file.Path, "/") {
		return nil
	}
	// Download server-side only. A Telegram file URL embeds the private bot token.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, botEndpoint(ctx)+"/file/bot"+token+"/"+file.Path, nil)
	if err != nil {
		return nil
	}
	res, err := s.client.Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength > maxAvatarBytes {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAvatarBytes+1))
	if err != nil || len(data) > maxAvatarBytes {
		return nil
	}
	return thumbnail(data)
}

// Bound memory and remove metadata before caching the JPEG in the owner's row.
func thumbnail(data []byte) []byte {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || min(cfg.Width, cfg.Height) <= 0 || max(cfg.Width, cfg.Height) > 1024 {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	size := min(avatarSize, cfg.Width, cfg.Height)
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var out bytes.Buffer
	if jpeg.Encode(&out, dst, &jpeg.Options{Quality: 85}) != nil {
		return nil
	}
	return out.Bytes()
}
