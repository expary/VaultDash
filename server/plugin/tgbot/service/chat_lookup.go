package service

import (
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"gorm.io/gorm"
)

type chatKey struct {
	bot  uint
	chat string
}

// 用本地 Bot 和聊天 ID 配对。一次读取当前页用到的缩略图，同一目标只查一次。
type chatProfiles map[chatKey]*model.TgChatProfile

func (profiles chatProfiles) add(bot uint, ids ...string) {
	for _, id := range ids {
		if id != "" {
			profiles[chatKey{bot, id}] = nil
		}
	}
}

func (profiles chatProfiles) load(db *gorm.DB, owner uint) error {
	if len(profiles) == 0 {
		return nil
	}
	byBot := make(map[uint][]string)
	for key := range profiles {
		byBot[key.bot] = append(byBot[key.bot], key.chat)
	}
	filter := db.Session(&gorm.Session{NewDB: true})
	for bot, ids := range byBot {
		filter = filter.Or("(g.bot_record_id = ? AND g.chat_id IN ?)", bot, ids)
	}
	var rows []model.TgChatProfile
	if db.Table("telegram_bot_groups g").Select("g.bot_record_id, g.chat_id, g.title, g.type, g.avatar, g.avatar_status").
		Joins("JOIN telegram_bots b ON b.id = g.bot_record_id AND b.owner_id = ?", owner).
		Where(filter).Find(&rows).Error != nil {
		return errStorage
	}
	for i := range rows {
		g := &rows[i]
		profiles[chatKey{g.BotRecordID, g.ChatID}] = g
	}
	return nil
}
