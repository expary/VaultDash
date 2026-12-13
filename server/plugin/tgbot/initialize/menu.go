package initialize

import (
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"gorm.io/gorm"
)

// Menu 仅给初次创建的菜单授予默认角色，保留之后的授权调整。
func Menu(tx *gorm.DB) error {
	menus := []system.SysBaseMenu{
		{Name: "Telegram", Path: "telegram", Component: "view/routerHolder.vue", Sort: 2, Meta: system.Meta{Title: "Telegram", Icon: "promotion"}},
		{Name: "TelegramBots", Path: "bots", Component: "plugin/tgbot/view/index.vue", Sort: 1, Meta: system.Meta{Title: "Bot 管理", Icon: "chat-dot-round"}},
	}
	for i := range menus {
		m := &menus[i]
		if i > 0 {
			m.ParentId = menus[0].ID
		}
		result := tx.Where("name = ?", m.Name).FirstOrCreate(m)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 0 {
			grant := system.SysAuthorityMenu{MenuId: strconv.FormatUint(uint64(m.ID), 10), AuthorityId: "888"}
			if err := tx.Create(&grant).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
