package initialize

import (
	"path/filepath"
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
	require.NoError(t, db.AutoMigrate(&system.SysBaseMenu{}, &system.SysApi{}, &system.SysAuthorityMenu{}, &adapter.CasbinRule{}))
	return db
}

func TestInstallRespectsExistingPermissions(t *testing.T) {
	db := installTestDB(t)
	require.NoError(t, Install(db))
	require.NoError(t, Install(db))
	var menus []system.SysBaseMenu
	require.NoError(t, db.Order("id").Find(&menus).Error)
	require.Len(t, menus, 6)
	require.Equal(t, menus[0].ID, menus[1].ParentId)
	require.Equal(t, "TelegramBots", menus[1].Name)
	var count int64
	require.NoError(t, db.Model(&system.SysApi{}).Count(&count).Error)
	require.EqualValues(t, 26, count)
	require.NoError(t, db.Model(&system.SysAuthorityMenu{}).Where("sys_authority_authority_id = ?", "888").Count(&count).Error)
	require.EqualValues(t, 6, count)
	require.NoError(t, db.Model(&adapter.CasbinRule{}).Where("v0 = ?", "888").Count(&count).Error)
	require.EqualValues(t, 26, count)
	// An administrator can revoke access to the menu and individual operations.
	require.NoError(t, db.Where("sys_base_menu_id = ?", menus[1].ID).Delete(&system.SysAuthorityMenu{}).Error)
	require.NoError(t, db.Where("v1 = ?", "/tgBot/deleteTgBot").Delete(&adapter.CasbinRule{}).Error)
	require.NoError(t, Install(db))
	require.NoError(t, db.Model(&system.SysAuthorityMenu{}).Count(&count).Error)
	require.EqualValues(t, 5, count)
	require.NoError(t, db.Model(&adapter.CasbinRule{}).Count(&count).Error)
	require.EqualValues(t, 25, count)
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
		require.EqualValues(t, 26, count)
	}
}
