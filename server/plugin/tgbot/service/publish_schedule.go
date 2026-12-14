package service

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var publishBeijing = time.FixedZone("UTC+8", 8*60*60)

// 与收录和任务创建使用同一事务。锁定目标唯一的订阅，串行分配该目标的名额。
// SQLite 在此之前已写入合集和编排，其他数据库对规则和预订使用锁定读。
func scheduleAutomaticPost(tx *gorm.DB, task *model.TgPublishTask) error {
	scope := func() *gorm.DB {
		return publishScope(tx.Clauses(clause.Locking{Strength: "UPDATE"}), task.OwnerID, task.BotRecordID).
			Where("target_id = ?", task.TargetID)
	}
	var rule model.TgPublishRule
	if err := scope().Select("schedule").Where("id = ?", task.RuleID).Take(&rule).Error; err != nil {
		return fileResult(err)
	}
	// 新任务冻结计划，错过时段后继续按原计划分配。两条路径都锁定同一条规则。
	if task.ID == 0 {
		task.Schedule = rule.Schedule
	}
	if len(task.Schedule) == 0 {
		return nil
	}
	slots, err := normalizePublishSchedule(task.Schedule)
	if err != nil {
		return err
	}
	// 只算该目标的自动主帖。重试只改 next_at，取消未发主帖会释放 dedupe_key。
	var reserved []time.Time
	if err := scope().Model(&model.TgPublishTask{}).
		Where("automatic = ? AND dedupe_key IS NOT NULL AND scheduled_at >= ?", true, task.ScheduledAt).
		Pluck("scheduled_at", &reserved).Error; err != nil {
		return errStorage
	}
	at := nextPublishSlot(slots, task.ScheduledAt, reserved)
	task.ScheduledAt, task.NextAt = at, at
	return nil
}

func publishMidnight(at time.Time) time.Time {
	local := at.In(publishBeijing)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, publishBeijing).UTC()
}

func publishSlotAt(day time.Time, slot model.TgPublishSlot) time.Time {
	clock, _ := time.Parse("15:04", slot.Time) // normalizePublishSchedule 已校验
	return day.Add(time.Duration(clock.Hour()*60+clock.Minute()) * time.Minute)
}

// 同一批主帖可以按发送间隔排队，最晚到下一时点或北京时间次日零点。
// 已发主帖的回复和需要人工核对的回执不会因为跨时段而重新排队。
func missedPublishSlot(task model.TgPublishTask, now time.Time) bool {
	if !task.Automatic || len(task.Schedule) == 0 || task.PostID != 0 || task.PendingReceipt {
		return false
	}
	day := publishMidnight(task.ScheduledAt)
	for _, slot := range task.Schedule {
		if at := publishSlotAt(day, slot); at.After(task.ScheduledAt) {
			return !now.Before(at)
		}
	}
	return !now.Before(day.AddDate(0, 0, 1))
}

func rescheduleMissedPost(tx *gorm.DB, task model.TgPublishTask, now time.Time) error {
	task.ScheduledAt = now
	if err := scheduleAutomaticPost(tx, &task); err != nil {
		return err
	}
	return mutationResult(tx.Model(&task).
		Where("status = ? AND lease = ? AND version = ? AND pending_receipt = ? AND post_id = 0", task.Status, task.Lease, task.Version, false).
		Updates(map[string]any{
			"scheduled_at": task.ScheduledAt, "next_at": task.NextAt, "status": "queued",
			"lease": "", "version": task.Version + 1, "last_error": "已错过原发布时间，顺延至下一个可用时段",
		}))
}

// slots 已按北京时间排序。脚本预约时间是下界，时段满额后依次顺延到次日。
func nextPublishSlot(slots []model.TgPublishSlot, earliest time.Time, reserved []time.Time) time.Time {
	used := make(map[time.Time]int)
	for _, at := range reserved {
		used[at.UTC()]++
	}
	for day := publishMidnight(earliest); ; day = day.AddDate(0, 0, 1) {
		for _, slot := range slots {
			at := publishSlotAt(day, slot)
			if !at.Before(earliest) && used[at] < slot.Count {
				return at
			}
		}
	}
}
