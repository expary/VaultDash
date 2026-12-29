package initialize

import (
	adapter "github.com/casbin/gorm-adapter/v3"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"gorm.io/gorm"
)

// Api 为首次安装的接口授予默认权限。已有接口仅迁移路径，避免重置各角色授权。
func Api(tx *gorm.DB) error {
	// 移除旧版服务切换操作，保留各角色对查询接口的原有授权。
	const retired = "/tgBot/switchTgBotEndpoint"
	const localStatusDescription = "检查本地 Telegram Bot API 服务"
	if err := tx.Where("path = ? AND method = ?", retired, "PUT").Delete(&system.SysApi{}).Error; err != nil {
		return err
	}
	if err := tx.Where("ptype = ? AND v1 = ? AND v2 = ?", "p", retired, "PUT").Delete(&adapter.CasbinRule{}).Error; err != nil {
		return err
	}
	if err := tx.Model(&system.SysApi{}).Where("path = ? AND method = ? AND description = ?", "/tgBot/getTgBotEndpoint", "GET", "检查本地 Telegram 服务及 Bot API 模式").Update("description", localStatusDescription).Error; err != nil {
		return err
	}

	if err := tx.Model(&system.SysApi{}).Where("path = ? AND method = ? AND description = ?", "/tgBot/deleteTgResource", "DELETE", "删除资源、分享及 Telegram 仓库消息").Update("description", "删除本地合集与分享，保留 Telegram 原件").Error; err != nil {
		return err
	}

	endpoints := []struct {
		method, path, previous, description string
	}{
		{"GET", "/tgBot/getTgDashboard", "", "查询本人 Telegram 运营看板"},
		{"POST", "/tgBot/syncTgDashboardChannel", "", "更新本人 Bot 的频道订阅人数和主帖指标"},
		{"GET", "/tgBot/getTgPublishResourceList", "", "分页查询本人 Bot 的可发布合集"},
		{"GET", "/tgBot/getTgPublishCategoryList", "", "分页查询本人 Bot 的资源分类"},
		{"PUT", "/tgBot/saveTgPublishCategory", "", "新增或编辑资源分类"},
		{"DELETE", "/tgBot/deleteTgPublishCategory", "", "删除未被使用的资源分类"},
		{"GET", "/tgBot/getTgPublishTargetList", "", "分页查询本人 Bot 的发布目标"},
		{"PUT", "/tgBot/saveTgPublishTarget", "", "新增或编辑发布目标"},
		{"DELETE", "/tgBot/deleteTgPublishTarget", "", "删除未被使用的发布目标"},
		{"GET", "/tgBot/getTgPublishTemplateList", "", "分页查询本人 Bot 的发布模板"},
		{"PUT", "/tgBot/saveTgPublishTemplate", "", "新增或编辑发布模板"},
		{"DELETE", "/tgBot/deleteTgPublishTemplate", "", "删除未被使用的发布模板"},
		{"GET", "/tgBot/getTgPublishRuleList", "", "分页查询本人 Bot 的分发规则"},
		{"PUT", "/tgBot/saveTgPublishRule", "", "新增或编辑分发规则"},
		{"DELETE", "/tgBot/deleteTgPublishRule", "", "删除未被使用的分发规则"},
		{"GET", "/tgBot/getTgPublishTaskList", "", "分页查询本人 Bot 的发布队列和记录"},
		{"POST", "/tgBot/previewTgPublish", "", "预览合集分类、媒体和各发布目标"},
		{"PUT", "/tgBot/saveTgPublishSelection", "", "保存合集的发布编排"},
		{"POST", "/tgBot/submitTgPublish", "", "按预览确认指定目标和发布时间"},
		{"PUT", "/tgBot/updateTgPublishTask", "", "取消、重试发布任务或核对未确认的发送结果"},
		{"GET", "/tgBot/getTgPublishThumbnail", "", "获取本人合集预览图的 JPEG 缩略图"},
		{"GET", "/tgBot/getTgBotPublicKey", "/tgBot/publicKey", "获取 Bot 加密公钥"},
		{"GET", "/tgBot/getTgBotList", "/tgBot/list", "分页获取暂存的 Bot"},
		{"POST", "/tgBot/createTgBot", "/tgBot/create", "暂存 Bot"},
		{"PUT", "/tgBot/updateTgBot", "/tgBot/update", "编辑 Bot"},
		{"DELETE", "/tgBot/deleteTgBot", "/tgBot/delete", "移除 Bot"},
		{"POST", "/tgBot/checkTgBot", "/tgBot/check", "检测 Bot 并同步资料"},
		{"GET", "/tgBot/getTgBotGroupList", "/tgBot/groups", "获取已核验的群聊和频道"},
		{"POST", "/tgBot/verifyTgBotGroup", "/tgBot/verifyGroup", "核验 Bot 所在群聊或频道"},
		{"POST", "/tgBot/syncTgBotGroups", "/tgBot/discoverGroups", "同步 Bot 群聊和频道"},
		{"GET", "/tgBot/getTgFileConfig", "", "查询 Bot 文件管理设置与运行状态"},
		{"PUT", "/tgBot/updateTgFileConfig", "", "保存 Bot 文件管理设置并更新接收状态"},
		{"GET", "/tgBot/getTgUploadInvite", "", "读取本人的 Bot 上传加入码"},
		{"POST", "/tgBot/resetTgUploadInvite", "", "更换本人的 Bot 上传加入码"},
		{"DELETE", "/tgBot/removeTgUploadAdmin", "", "移除指定 Bot 的上传管理员"},
		{"GET", "/tgBot/getTgUploadApplicationList", "", "查询 Bot 的待审上传申请"},
		{"PUT", "/tgBot/reviewTgUploadApplication", "", "允许或拒绝 Bot 上传申请"},
		{"GET", "/tgBot/getTgWarehouseList", "", "分页查询本人的文件仓库"},
		{"POST", "/tgBot/createTgWarehouse", "", "核验并绑定 Bot 私密群组"},
		{"PUT", "/tgBot/updateTgWarehouse", "", "更新文件仓库名称或启用状态"},
		{"POST", "/tgBot/verifyTgWarehouse", "", "重新核验文件仓库权限"},
		{"DELETE", "/tgBot/deleteTgWarehouse", "", "解绑空仓库，保留 Telegram 消息"},
		{"GET", "/tgBot/getTgResourceList", "", "分页查询本人的资源合集"},
		{"GET", "/tgBot/getTgResource", "", "获取合集内容、顺序和分享链接"},
		{"PUT", "/tgBot/updateTgResource", "", "更新合集资料或按版本调整目录顺序"},
		{"DELETE", "/tgBot/deleteTgResource", "", "删除本地合集与分享，保留 Telegram 原件"},
		{"GET", "/tgBot/getTgShareList", "", "分页查询本人的分享链接"},
		{"POST", "/tgBot/createTgShare", "", "创建合集分享链接"},
		{"PUT", "/tgBot/updateTgShare", "", "编辑合集分享规则"},
		{"POST", "/tgBot/resetTgShare", "", "重新生成分享码，旧链接失效"},
		{"DELETE", "/tgBot/deleteTgShare", "", "移除指定分享链接"},
		{"POST", "/tgBot/createTgUploadTask", "", "创建原文件批量上传任务"},
		{"POST", "/tgBot/importTgMessages", "", "直接入库已发送的 Telegram 消息"},
		{"POST", "/tgBot/uploadTgFileChunk", "", "按文件序号和字节偏移接收二进制分片"},
		{"POST", "/tgBot/completeTgUploadTask", "", "完成传输并排队入库"},
		{"POST", "/tgBot/retryTgUploadTask", "", "重试上传任务，回执不明时需确认"},
		{"POST", "/tgBot/cancelTgUploadTask", "", "取消上传并删除任务临时文件"},
		{"GET", "/tgBot/getTgUploadTask", "", "查询上传任务及文件进度"},
		{"GET", "/tgBot/getTgUploadTaskList", "", "分页查询上传任务"},
		{"GET", "/tgBot/getTgUploadKeyList", "", "分页查询上传接口及授权范围，默认仅可用密钥"},
		{"GET", "/tgBot/getTgUploadCallList", "", "分页查询上传接口调用记录"},
		{"POST", "/tgBot/createTgUploadKey", "", "登记仓库上传密钥摘要及 IP 白名单"},
		{"DELETE", "/tgBot/revokeTgUploadKey", "", "撤销上传密钥"},
		{"GET", "/tgBot/getTgBotEndpoint", "", localStatusDescription},
		{"GET", "/tgBot/getTgDeliveryList", "", "按用户和分享链接分页查询最新领取进度"},
		{"DELETE", "/tgBot/deleteTgDelivery", "", "删除已结束的领取记录，保留领取凭据与统计"},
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
	if previous == "" {
		return nil
	}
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
