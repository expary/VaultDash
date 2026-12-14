package initialize

import (
	"path/filepath"
	"strconv"
	"testing"

	adapter "github.com/casbin/gorm-adapter/v3"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func installTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "install.db")), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { conn.Close() })
	require.NoError(t, db.AutoMigrate(&system.SysBaseMenu{}, &system.SysApi{}, &system.SysAuthorityMenu{}, &adapter.CasbinRule{},
		&system.SysBaseMenuParameter{}, &system.SysBaseMenuBtn{}, &system.SysAuthorityBtn{}, &system.SysAuthority{}))
	return db
}

func TestInstallRespectsExistingPermissions(t *testing.T) {
	db := installTestDB(t)
	require.NoError(t, Install(db))
	require.NoError(t, Install(db))
	var menus []system.SysBaseMenu
	require.NoError(t, db.Order("id").Find(&menus).Error)
	require.Len(t, menus, 4)
	require.Equal(t, menus[0].ID, menus[3].ParentId)
	require.Equal(t, "TelegramPublishing", menus[3].Name)
	require.Equal(t, "plugin/tgbot/view/publishing.vue", menus[3].Component)
	var publishTabs []string
	require.NoError(t, db.Model(&system.SysBaseMenuBtn{}).Where("sys_base_menu_id = ?", menus[3].ID).Order("id").Pluck("name", &publishTabs).Error)
	require.Equal(t, []string{"pending", "targets", "categories", "rules", "templates", "queue", "history"}, publishTabs)
	require.Equal(t, menus[0].ID, menus[1].ParentId)
	require.Equal(t, "TelegramBots", menus[1].Name)
	require.Equal(t, menus[0].ID, menus[2].ParentId)
	require.Equal(t, "TelegramFiles", menus[2].Name)
	require.Equal(t, "TG 文件管理", menus[2].Title)
	require.Equal(t, "plugin/tgbot/view/files.vue", menus[2].Component)
	require.Equal(t, "files", menus[2].Path)
	var buttons []string
	require.NoError(t, db.Model(&system.SysBaseMenuBtn{}).Where("sys_base_menu_id = ?", menus[2].ID).Order("id").Pluck("name", &buttons).Error)
	require.Equal(t, []string{"warehouses", "resources", "shares", "deliveries", "interfaces"}, buttons)
	var count int64
	require.NoError(t, db.Model(&system.SysApi{}).Count(&count).Error)
	require.EqualValues(t, 62, count)
	require.NoError(t, db.Model(&system.SysAuthorityMenu{}).Where("sys_authority_authority_id = ?", "888").Count(&count).Error)
	require.EqualValues(t, 4, count)
	require.NoError(t, db.Model(&system.SysAuthorityBtn{}).Where("authority_id = ? AND sys_menu_id = ?", 888, menus[2].ID).Count(&count).Error)
	require.EqualValues(t, 5, count)
	require.NoError(t, db.Model(&adapter.CasbinRule{}).Where("v0 = ?", "888").Count(&count).Error)
	require.EqualValues(t, 62, count)
	// An administrator can revoke access to the menu and individual operations.
	require.NoError(t, db.Where("sys_base_menu_id = ?", menus[1].ID).Delete(&system.SysAuthorityMenu{}).Error)
	require.NoError(t, db.Where("v1 = ?", "/tgBot/deleteTgBot").Delete(&adapter.CasbinRule{}).Error)
	require.NoError(t, Install(db))
	require.NoError(t, db.Model(&system.SysAuthorityMenu{}).Count(&count).Error)
	require.EqualValues(t, 3, count)
	require.NoError(t, db.Model(&adapter.CasbinRule{}).Count(&count).Error)
	require.EqualValues(t, 61, count)
}

func TestInstallMigratesFileTabsByRole(t *testing.T) {
	db := installTestDB(t)
	parent := system.SysBaseMenu{Name: "Telegram", Path: "telegram"}
	require.NoError(t, db.Create(&parent).Error)
	require.NoError(t, db.Create(&system.SysAuthority{AuthorityId: 123, DefaultRouter: "TelegramDeliveries"}).Error)
	for _, tab := range []struct {
		name, path string
		roles      []string
	}{
		{"TelegramWarehouses", "warehouses", []string{"456"}},
		{"TelegramResources", "resources", nil},
		{"TelegramShares", "shares", []string{"456"}},
		{"TelegramDeliveries", "deliveries", []string{"123", "456"}},
	} {
		old := system.SysBaseMenu{Name: tab.name, ParentId: parent.ID, Component: "plugin/tgbot/view/" + tab.path + ".vue"}
		require.NoError(t, db.Create(&old).Error)
		for _, role := range tab.roles {
			grant := system.SysAuthorityMenu{MenuId: strconv.Itoa(int(old.ID)), AuthorityId: role}
			require.NoError(t, db.Create(&grant).Error)
		}
	}
	require.NoError(t, Install(db))
	require.NoError(t, Install(db))
	var menu system.SysBaseMenu
	require.NoError(t, db.Where("name = ?", "TelegramFiles").First(&menu).Error)
	var names []string
	require.NoError(t, db.Model(&system.SysBaseMenu{}).Where("parent_id = ?", parent.ID).Pluck("name", &names).Error)
	require.ElementsMatch(t, []string{"TelegramFiles", "TelegramBots", "TelegramPublishing"}, names)
	var role system.SysAuthority
	require.NoError(t, db.First(&role, 123).Error)
	require.Equal(t, menu.Name, role.DefaultRouter)
	var grants []string
	require.NoError(t, db.Model(&system.SysAuthorityMenu{}).Where("sys_base_menu_id = ?", menu.ID).Pluck("sys_authority_authority_id", &grants).Error)
	require.ElementsMatch(t, []string{"123", "456"}, grants)
	var buttons []system.SysAuthorityBtn
	require.NoError(t, db.Preload("SysBaseMenuBtn").Where("sys_menu_id = ?", menu.ID).Find(&buttons).Error)
	var permissions []string
	for _, btn := range buttons {
		permissions = append(permissions, strconv.Itoa(int(btn.AuthorityId))+"/"+btn.SysBaseMenuBtn.Name)
	}
	require.ElementsMatch(t, []string{"123/deliveries", "456/warehouses", "456/shares", "456/deliveries"}, permissions)
	require.NoError(t, db.Where("authority_id = ?", 123).Delete(&system.SysAuthorityBtn{}).Error)
	require.NoError(t, Install(db))
	var count int64
	require.NoError(t, db.Model(&system.SysAuthorityBtn{}).Where("authority_id = ?", 123).Count(&count).Error)
	require.Zero(t, count)
}

func TestInstallMigratesExistingApiGrants(t *testing.T) {
	db := installTestDB(t)
	old := system.SysApi{Method: "GET", Path: "/tgBot/list"}
	require.NoError(t, db.Create(&old).Error)
	// 旧列表只授予自定义角色，旧删除接口已撤销全部授权。
	require.NoError(t, db.Create(&system.SysApi{Method: "DELETE", Path: "/tgBot/delete"}).Error)
	require.NoError(t, db.Create(&system.SysApi{Method: "POST", Path: "/tgBot/check"}).Error)
	require.NoError(t, db.Create(&system.SysApi{Method: "POST", Path: "/tgBot/checkTgBot"}).Error)
	for _, grant := range []adapter.CasbinRule{
		{Ptype: "p", V0: "123", V1: "/tgBot/list", V2: "GET"},
		{Ptype: "p", V0: "456", V1: "/tgBot/list", V2: "GET"},
		{Ptype: "p", V0: "123", V1: "/tgBot/check", V2: "POST"},
		{Ptype: "p", V0: "123", V1: "/tgBot/checkTgBot", V2: "POST"},
	} {
		require.NoError(t, db.Create(&grant).Error)
	}
	for range 2 {
		require.NoError(t, Install(db))
		var current system.SysApi
		require.NoError(t, db.First(&current, old.ID).Error)
		require.Equal(t, "/tgBot/getTgBotList", current.Path)
		var roles []string
		require.NoError(t, db.Model(&adapter.CasbinRule{}).Where("v1 = ?", current.Path).Order("v0").Pluck("v0", &roles).Error)
		require.Equal(t, []string{"123", "456"}, roles)
		var count int64
		require.NoError(t, db.Model(&adapter.CasbinRule{}).Where("v1 IN ?", []string{"/tgBot/list", "/tgBot/check", "/tgBot/delete", "/tgBot/deleteTgBot"}).Count(&count).Error)
		require.Zero(t, count)
		require.NoError(t, db.Model(&adapter.CasbinRule{}).Where("v1 = ?", "/tgBot/checkTgBot").Count(&count).Error)
		require.EqualValues(t, 1, count)
		require.NoError(t, db.Model(&system.SysApi{}).Count(&count).Error)
		require.EqualValues(t, 62, count)
	}
}

func TestInstallRetiresOnlyEndpointSwitch(t *testing.T) {
	db := installTestDB(t)
	const retired = "/tgBot/switchTgBotEndpoint"
	const status = "/tgBot/getTgBotEndpoint"
	require.NoError(t, db.Create(&system.SysApi{Method: "PUT", Path: retired}).Error)
	require.NoError(t, db.Create(&system.SysApi{Method: "GET", Path: status, Description: "检查本地 Telegram 服务及 Bot API 模式"}).Error)
	for _, rule := range []adapter.CasbinRule{
		{Ptype: "p", V0: "888", V1: retired, V2: "PUT"},
		{Ptype: "p", V0: "129", V1: retired, V2: "PUT"},
		{Ptype: "p", V0: "129", V1: status, V2: "GET"},
	} {
		require.NoError(t, db.Create(&rule).Error)
	}
	for range 2 {
		require.NoError(t, Install(db))
		var count int64
		require.NoError(t, db.Model(&system.SysApi{}).Where("path = ?", retired).Count(&count).Error)
		require.Zero(t, count)
		var row system.SysApi
		require.NoError(t, db.Where("path = ?", status).Take(&row).Error)
		require.Equal(t, "检查本地 Telegram Bot API 服务", row.Description)
		var allowed []string
		require.NoError(t, db.Model(&adapter.CasbinRule{}).Where("v1 IN ?", []string{status, retired}).Pluck("v0", &allowed).Error)
		require.Equal(t, []string{"129"}, allowed)
	}
}

func TestRetireOnlyFileUploadTab(t *testing.T) {
	db := installTestDB(t)
	require.NoError(t, Install(db))
	var menu system.SysBaseMenu
	require.NoError(t, db.Where("name = ?", "TelegramFiles").First(&menu).Error)
	for _, id := range []uint{menu.ID, menu.ID + 1} {
		btn := system.SysBaseMenuBtn{SysBaseMenuID: id, Name: "uploads"}
		require.NoError(t, db.Create(&btn).Error)
		require.NoError(t, db.Create(&system.SysAuthorityBtn{SysMenuID: id, AuthorityId: 123, SysBaseMenuBtnID: btn.ID}).Error)
	}
	require.NoError(t, Install(db))
	require.NoError(t, Install(db))
	var btns []system.SysBaseMenuBtn
	require.NoError(t, db.Where("name = ?", "uploads").Find(&btns).Error)
	require.Len(t, btns, 1)
	require.Equal(t, menu.ID+1, btns[0].SysBaseMenuID)
	var grants []system.SysAuthorityBtn
	require.NoError(t, db.Where("authority_id = ?", 123).Find(&grants).Error)
	require.Len(t, grants, 1)
	require.Equal(t, btns[0].ID, grants[0].SysBaseMenuBtnID)
}
