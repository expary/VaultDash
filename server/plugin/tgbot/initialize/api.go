package initialize

import (
	adapter "github.com/casbin/gorm-adapter/v3"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"gorm.io/gorm"
)

// Api 为首次安装的接口授予默认权限。已有接口仅迁移路径，避免重置各角色授权。
func Api(tx *gorm.DB) error {
	endpoints := []struct {
		method, path, previous, description string
	}{
		{"GET", "/tgBot/getTgBotPublicKey", "/tgBot/publicKey", "获取 Bot 加密公钥"},
		{"GET", "/tgBot/getTgBotList", "/tgBot/list", "分页获取暂存的 Bot"},
		{"POST", "/tgBot/createTgBot", "/tgBot/create", "暂存 Bot"},
		{"PUT", "/tgBot/updateTgBot", "/tgBot/update", "编辑 Bot"},
		{"DELETE", "/tgBot/deleteTgBot", "/tgBot/delete", "移除 Bot"},
		{"POST", "/tgBot/checkTgBot", "/tgBot/check", "检测 Bot 并同步资料"},
		{"GET", "/tgBot/getTgBotGroupList", "/tgBot/groups", "获取已核验的群聊和频道"},
		{"POST", "/tgBot/verifyTgBotGroup", "/tgBot/verifyGroup", "核验 Bot 所在群聊或频道"},
		{"POST", "/tgBot/syncTgBotGroups", "/tgBot/discoverGroups", "同步 Bot 群聊和频道"},
	}
	for _, endpoint := range endpoints {
		api := system.SysApi{ApiGroup: "Telegram Bot", Method: endpoint.method, Path: endpoint.path, Description: endpoint.description}
		if err := migrateApi(tx, endpoint.previous, api); err != nil {
			return err
		}
		result := tx.Where("path = ? AND method = ?", api.Path, api.Method).FirstOrCreate(&api)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			continue
		}
		grant := adapter.CasbinRule{Ptype: "p", V0: "888", V1: api.Path, V2: api.Method}
		if err := tx.Where(&grant).FirstOrCreate(&grant).Error; err != nil {
			return err
		}
	}
	return nil
}

func migrateApi(tx *gorm.DB, previous string, api system.SysApi) error {
	var old system.SysApi
	result := tx.Where("path = ? AND method = ?", previous, api.Method).Limit(1).Find(&old)
	if result.Error != nil || result.RowsAffected == 0 {
		return result.Error
	}
	var existing int64
	if err := tx.Model(&system.SysApi{}).Where("path = ? AND method = ?", api.Path, api.Method).Count(&existing).Error; err != nil {
		return err
	}
	if existing == 0 {
		if err := tx.Model(&old).Updates(map[string]any{"path": api.Path, "description": api.Description}).Error; err != nil {
			return err
		}
	} else if err := tx.Delete(&old).Error; err != nil {
		return err
	}

	// 逐条迁移，处理运维人员已经手动注册部分新路径的情况。
	var grants []adapter.CasbinRule
	if err := tx.Where("ptype = ? AND v1 = ? AND v2 = ?", "p", previous, api.Method).Find(&grants).Error; err != nil {
		return err
	}
	for _, grant := range grants {
		migrated := grant
		migrated.ID, migrated.V1 = 0, api.Path
		if err := tx.Where(&migrated).FirstOrCreate(&migrated).Error; err != nil {
			return err
		}
		if err := tx.Delete(&grant).Error; err != nil {
			return err
		}
	}
	return nil
}
