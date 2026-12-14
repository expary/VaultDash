package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/jpeg"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"golang.org/x/image/draw"
)

// 仅允许已入库、可用且属于当前账号的预览图，输出固定长边的 JPEG，去除原始元数据。
func (s *TgBotService) GetTgPublishThumbnail(ctx context.Context, owner, id uint) (string, error) {
	var item model.TgResourceItem
	db := s.db.WithContext(ctx)
	if err := db.Where("owner_id = ? AND id = ?", owner, id).Take(&item).Error; err != nil {
		return "", fileResult(err)
	}
	if publishKind(item) != "photo" {
		return "", errPublishMedia
	}
	var n int64
	if publishScope(db.Model(&model.TgResource{}), owner, item.BotRecordID).Where("id = ? AND status = ?", item.ResourceID, "ready").Count(&n).Error != nil || n != 1 {
		return "", errMissing
	}
	bot, err := s.findBot(ctx, owner, item.BotRecordID)
	if err != nil {
		return "", err
	}
	botID, raw, err := s.openToken(bot.SealedToken)
	defer clear(raw)
	if err != nil || botID != bot.BotID {
		return "", errToken
	}
	remote, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	a, err := s.publishFile(remote, string(raw), item, "photo", "photo")
	if err != nil {
		return "", err
	}
	defer a.file.Close()
	cfg, _, err := image.DecodeConfig(a.file)
	if err != nil || min(cfg.Width, cfg.Height) <= 0 || max(cfg.Width, cfg.Height) > 10000 || cfg.Width*cfg.Height > 16000000 {
		return "", errPublishMedia
	}
	if _, err = a.file.Seek(0, 0); err != nil {
		return "", errPublishMedia
	}
	src, _, err := image.Decode(a.file)
	if err != nil {
		return "", errPublishMedia
	}
	size := max(cfg.Width, cfg.Height, 360)
	dst := image.NewRGBA(image.Rect(0, 0, max(1, cfg.Width*360/size), max(1, cfg.Height*360/size)))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var buf bytes.Buffer
	if jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 82}) != nil {
		return "", errPublishMedia
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}
