package service

import (
	"context"
	"errors"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"gorm.io/gorm"
)

// DeleteTgResource 只清理本地目录与关联分享，不调用 Telegram。
// 批量在同一事务内完成，也允许清理旧版遗留的 deleting 资源。
func (s *TgBotService) DeleteTgResource(ctx context.Context, owner uint, ids ...uint) error {
	return deleteFileRecords(s.db.WithContext(ctx), ids, func(tx *gorm.DB, id uint) error {
		var pending int64
		if tx.Model(&model.TgFileDraft{}).Where("owner_id = ? AND append_to = ?", owner, id).Count(&pending).Error != nil {
			return errStorage
		}
		if pending > 0 {
			return errors.New("有未完成的追加，请先完成或取消收录")
		}
		return deleteResourceIndex(tx, owner, id)
	})
}
