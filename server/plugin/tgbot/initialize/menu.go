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
		{Name: "TelegramFiles", Path: "files", Component: "plugin/tgbot/view/files.vue", Sort: 2, Meta: system.Meta{Title: "TG 文件管理", Icon: "folder-opened", TransitionType: "none"}},
		{Name: "TelegramPublishing", Path: "publishing", Component: "plugin/tgbot/view/publishing.vue", Sort: 3, Meta: system.Meta{Title: "TG 发布管理", Icon: "position", TransitionType: "none"}},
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
		if result.RowsAffected == 0 {
			continue
		}
		if m.Name == "TelegramFiles" {
			if err := installFileTabs(tx, m); err != nil {
				return err
			}
			continue
		}
		if m.Name == "TelegramPublishing" {
			for _, tab := range []struct{ key, title string }{{"pending", "待发布"}, {"targets", "发布目标"}, {"categories", "资源分类"}, {"rules", "分发规则"}, {"templates", "发布模板"}, {"queue", "发布队列"}, {"history", "发布记录"}} {
				btn := system.SysBaseMenuBtn{SysBaseMenuID: m.ID, Name: tab.key, Desc: tab.title}
				if err := tx.Create(&btn).Error; err != nil {
					return err
				}
				if err := tx.Create(&system.SysAuthorityBtn{AuthorityId: 888, SysMenuID: m.ID, SysBaseMenuBtnID: btn.ID}).Error; err != nil {
					return err
				}
			}
		}
		grant := system.SysAuthorityMenu{MenuId: strconv.FormatUint(uint64(m.ID), 10), AuthorityId: "888"}
		if err := tx.Create(&grant).Error; err != nil {
			return err
		}
	}
	return installInterfaceTab(tx, menus[2].ID)
}

// 只移除旧上传页的按钮和关联授权，保留脚本接口、任务及其他标签的权限。
func installInterfaceTab(tx *gorm.DB, menuID uint) error {
	var obsolete []uint
	if err := tx.Model(&system.SysBaseMenuBtn{}).Where("sys_base_menu_id = ? AND name = ?", menuID, "uploads").Pluck("id", &obsolete).Error; err != nil {
		return err
	}
	if len(obsolete) > 0 {
		if err := tx.Where("sys_menu_id = ? AND sys_base_menu_btn_id IN ?", menuID, obsolete).Delete(&system.SysAuthorityBtn{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&system.SysBaseMenuBtn{}, obsolete).Error; err != nil {
			return err
		}
	}
	btn := system.SysBaseMenuBtn{SysBaseMenuID: menuID, Name: "interfaces", Desc: "接口管理"}
	r := tx.Where("sys_base_menu_id = ? AND name = ?", menuID, btn.Name).FirstOrCreate(&btn)
	if r.Error != nil || r.RowsAffected == 0 {
		return r.Error
	}
	var granted int64
	if err := tx.Model(&system.SysAuthorityMenu{}).Where("sys_base_menu_id = ? AND sys_authority_authority_id = ?", menuID, 888).Count(&granted).Error; err != nil {
		return err
	}
	if granted != 0 {
		return tx.Create(&system.SysAuthorityBtn{AuthorityId: 888, SysMenuID: menuID, SysBaseMenuBtnID: btn.ID}).Error
	}
	return nil
}

// installFileTabs 将旧菜单的角色授权逐项转为 GVA 按钮权限。仅首次创建页面时执行。
func installFileTabs(tx *gorm.DB, menu *system.SysBaseMenu) error {
	tabs := []struct{ route, key, title string }{
		{"TelegramWarehouses", "warehouses", "文件仓库"},
		{"TelegramResources", "resources", "资源管理"},
		{"TelegramShares", "shares", "分享管理"},
		{"TelegramDeliveries", "deliveries", "领取记录"},
	}
	var routes []string
	for _, tab := range tabs {
		routes = append(routes, tab.route)
	}
	var previous []system.SysBaseMenu
	if err := tx.Where("name IN ? AND component LIKE ?", routes, "plugin/tgbot/view/%").Find(&previous).Error; err != nil {
		return err
	}
	roles := make(map[string][]uint)
	var oldIDs []uint
	var oldNames []string
	for _, old := range previous {
		var ids []uint
		grants := tx.Model(&system.SysAuthorityMenu{}).Where("sys_base_menu_id = ?", old.ID)
		if err := grants.Distinct().Pluck("sys_authority_authority_id", &ids).Error; err != nil {
			return err
		}
		roles[old.Name] = ids
		oldIDs = append(oldIDs, old.ID)
		oldNames = append(oldNames, old.Name)
	}
	if len(previous) > 0 {
		if err := tx.Model(&system.SysAuthority{}).Where("default_router IN ?", oldNames).Update("default_router", menu.Name).Error; err != nil {
			return err
		}
		for _, model := range []any{&system.SysAuthorityMenu{}, &system.SysBaseMenuParameter{}, &system.SysBaseMenuBtn{}} {
			if err := tx.Where("sys_base_menu_id IN ?", oldIDs).Delete(model).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("sys_menu_id IN ?", oldIDs).Delete(&system.SysAuthorityBtn{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&previous).Error; err != nil {
			return err
		}
	}
	menuRoles := make(map[uint]bool)
	for _, tab := range tabs {
		btn := system.SysBaseMenuBtn{SysBaseMenuID: menu.ID, Name: tab.key, Desc: tab.title}
		if err := tx.Create(&btn).Error; err != nil {
			return err
		}
		ids := roles[tab.route]
		// 已撤销的菜单权限不得因合并页面而恢复。
		if len(previous) == 0 {
			ids = []uint{888}
		}
		for _, id := range ids {
			menuRoles[id] = true
			grant := system.SysAuthorityBtn{AuthorityId: id, SysMenuID: menu.ID, SysBaseMenuBtnID: btn.ID}
			if err := tx.Create(&grant).Error; err != nil {
				return err
			}
		}
	}
	for id := range menuRoles {
		grant := system.SysAuthorityMenu{MenuId: strconv.FormatUint(uint64(menu.ID), 10), AuthorityId: strconv.FormatUint(uint64(id), 10)}
		if err := tx.Create(&grant).Error; err != nil {
			return err
		}
	}
	return nil
}
