package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// copyPrivateFile 返回可写入目录的仓库回执。零值表示本条已跳过，接收器可以继续。
func (s *TgBotService) copyPrivateFile(ctx context.Context, bot model.TgBot, token string, warehouse model.TgWarehouse, resourceID, epoch uint, u fileUpdate) (model.TgFileCopy, error) {
	db := s.db.WithContext(ctx)
	m := u.Message
	chat := strconv.FormatInt(m.Chat.ID, 10)
	skip := func(text string) (model.TgFileCopy, error) {
		s.fileNotice(ctx, token, chat, 0, text, nil)
		return model.TgFileCopy{}, nil
	}
	uncertain := func() (model.TgFileCopy, error) {
		return skip(fmt.Sprintf("私聊消息 %d 的转存结果未确认，未收录，也不会自动重发。请先核对仓库并清理多余副本，再用新消息补发。", m.ID))
	}
	var receipt model.TgFileCopy
	if db.Where("owner_id = ? AND bot_record_id = ? AND source_chat_id = ? AND source_message_id = ?", bot.OwnerID, bot.ID, chat, m.ID).Limit(1).Find(&receipt).Error != nil {
		return model.TgFileCopy{}, errStorage
	}
	if receipt.ID != 0 {
		// 仅限原仓库和原草稿；恢复目录不再请求 Telegram。
		if receipt.MessageID <= 0 || receipt.WarehouseID != warehouse.ID || receipt.ChatID != warehouse.ChatID || receipt.ResourceID != resourceID {
			return uncertain()
		}
		return receipt, nil
	}
	// 私聊资料转存前重新判断目的群是否仍为私密，避免旧授权造成误发。
	if err := s.checkIntakeTarget(ctx, bot, token, warehouse); err != nil {
		if errors.Is(err, errWarehouse) {
			return skip("仓库权限或可见性已变化，已停止转存。请重新核验。")
		}
		return model.TgFileCopy{}, err
	}
	receipt = model.TgFileCopy{
		OwnerID: bot.OwnerID, BotRecordID: bot.ID, SourceChatID: chat, SourceMessageID: m.ID,
		WarehouseID: warehouse.ID, ChatID: warehouse.ChatID, ResourceID: resourceID, QueueEpoch: epoch, UpdateID: u.UpdateID,
	}
	// 先按来源占位。若原接收器在核验期间刚提交了目录，不能再次复制。
	err := fileTransaction(db, func(tx *gorm.DB) error {
		if err := lockIntakeWarehouse(tx, warehouse); err != nil {
			return err
		}
		if resourceID != 0 {
			// 与后台删除草稿串行，避免在核验期间草稿已被删除后仍向仓库发起复制。
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").
				Where("id = ? AND owner_id = ? AND warehouse_id = ? AND status = 'draft'", resourceID, bot.OwnerID, warehouse.ID).Take(&model.TgResource{}).Error
			if err != nil {
				return fileResult(err)
			}
		}
		if tx.Create(&receipt).Error != nil {
			return errStorage
		}
		var indexed int64
		if tx.Model(&model.TgResourceItem{}).Where("bot_record_id = ? AND source_chat_id = ? AND source_message_id = ?", bot.ID, chat, m.ID).Count(&indexed).Error != nil {
			return errStorage
		}
		if indexed != 0 {
			if tx.Delete(&receipt).Error != nil {
				return errStorage
			}
			receipt = model.TgFileCopy{}
		}
		return nil
	})
	if err != nil || receipt.ID == 0 {
		return model.TgFileCopy{}, err
	}
	copied, code, retry := fileCall[copyReceipt](ctx, s.client, token, "copyMessage", map[string]any{"from_chat_id": m.Chat.ID, "chat_id": warehouse.ChatID, "message_id": m.ID})
	// 接收器停止时仍尽量记录已收到的明确结果，不延长 Telegram 请求或目录写入。
	write, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	db = s.db.WithContext(write)
	if code >= 400 && code < 500 && code != http.StatusRequestTimeout {
		// Telegram 明确拒绝了本次请求，只有限流才交给接收器按期限重试。
		if err := mutationResult(db.Where("message_id = 0").Delete(&receipt)); err != nil {
			return model.TgFileCopy{}, err
		}
		if code == http.StatusTooManyRequests {
			return model.TgFileCopy{}, telegramRateLimit(max(retry, 1))
		}
		return skip("这条消息未能转存，已跳过。请确认仓库权限后重新发送。")
	}
	if code != http.StatusOK || !copied.valid(warehouse.ChatID) {
		return uncertain()
	}
	// 与后续目录分开提交。此处中断时占位仍在，重放只能进入人工核对。
	if err := mutationResult(db.Model(&receipt).Where("message_id = 0").UpdateColumn("message_id", copied.ID)); err != nil {
		return model.TgFileCopy{}, err
	}
	receipt.MessageID = copied.ID
	return receipt, nil
}
