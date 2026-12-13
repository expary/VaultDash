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
		{Name: "TelegramWarehouses", Path: "warehouses", Component: "plugin/tgbot/view/warehouses.vue", Sort: 2, Meta: system.Meta{Title: "文件仓库", Icon: "folder-opened"}},
		{Name: "TelegramResources", Path: "resources", Component: "plugin/tgbot/view/resources.vue", Sort: 3, Meta: system.Meta{Title: "资源管理", Icon: "files"}},
		{Name: "TelegramShares", Path: "shares", Component: "plugin/tgbot/view/shares.vue", Sort: 4, Meta: system.Meta{Title: "分享管理", Icon: "link"}},
		{Name: "TelegramDeliveries", Path: "deliveries", Component: "plugin/tgbot/view/deliveries.vue", Sort: 5, Meta: system.Meta{Title: "领取记录", Icon: "document-checked"}},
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
