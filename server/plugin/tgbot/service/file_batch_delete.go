package service

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 同一批次在一个事务内完成。无权操作、状态不符或缺失任一条时全部回滚。
func deleteFileRecords(db *gorm.DB, ids []uint, remove func(*gorm.DB, uint) error) error {
	var err error
	ids, err = fileDeleteIDs(ids)
	if err != nil {
		return err
	}
	return fileTransaction(db, func(tx *gorm.DB) error {
		for _, id := range ids {
			if err := remove(tx, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func fileDeleteIDs(ids []uint) ([]uint, error) {
	if len(ids) == 0 || len(ids) > 100 {
		return nil, errors.New("请选择 1 至 100 条记录")
	}
	ids = slices.Clone(ids)
	slices.Sort(ids)
	for i, id := range ids {
		if id == 0 || i > 0 && ids[i-1] == id {
			return nil, errors.New("记录编号必须为不重复的正整数")
		}
	}
	return ids, nil
}

func (s *TgBotService) DeleteTgDelivery(ctx context.Context, owner uint, ids ...uint) error {
	return deleteFileRecords(s.db.WithContext(ctx), ids, func(tx *gorm.DB, id uint) error {
		var row model.TgDelivery
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("owner_id = ? AND id = ? AND hidden_at IS NULL", owner, id).Take(&row).Error; err != nil {
			return fileResult(err)
		}
		if row.Status != "success" && row.Status != "failed" && row.Status != "partial" || row.Waiting || row.Reserved || row.PendingReceipt {
			return errors.New("领取仍在处理或等待续领，请结束后再删除记录")
		}
		return mutationResult(tx.Model(&row).Where("owner_id = ?", owner).UpdateColumn("hidden_at", time.Now().UTC()))
	})
}
