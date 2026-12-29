package router

import "github.com/gin-gonic/gin"

type TgBotRouter struct{}

// InitTgBotRouter 所有接口均需鉴权。请求和响应含私密资料，避免通用操作日志记录正文。
func (r *TgBotRouter) InitTgBotRouter(private *gin.RouterGroup) {
	private.GET("getTgDashboard", tgBotApi.GetTgDashboard)
	private.POST("syncTgDashboardChannel", tgBotApi.SyncTgDashboardChannel)
	private.GET("getTgBotPublicKey", tgBotApi.GetTgBotPublicKey) // 获取 Bot 加密公钥
	private.GET("getTgBotList", tgBotApi.GetTgBotList)           // 分页获取暂存的 Bot
	private.POST("createTgBot", tgBotApi.CreateTgBot)            // 暂存 Bot
	private.PUT("updateTgBot", tgBotApi.UpdateTgBot)             // 编辑 Bot
	private.DELETE("deleteTgBot", tgBotApi.DeleteTgBot)          // 移除 Bot
	private.POST("checkTgBot", tgBotApi.CheckTgBot)              // 检测 Bot 并同步资料
	private.GET("getTgBotGroupList", tgBotApi.GetTgBotGroupList) // 获取已核验的群聊和频道
	private.POST("verifyTgBotGroup", tgBotApi.VerifyTgBotGroup)  // 核验 Bot 所在群聊或频道
	private.POST("syncTgBotGroups", tgBotApi.SyncTgBotGroups)    // 同步 Bot 群聊和频道
	private.GET("getTgFileConfig", tgBotApi.GetTgFileConfig)
	private.PUT("updateTgFileConfig", tgBotApi.UpdateTgFileConfig)
	private.GET("getTgUploadInvite", tgBotApi.GetTgUploadInvite)
	private.POST("resetTgUploadInvite", tgBotApi.ResetTgUploadInvite)
	private.DELETE("removeTgUploadAdmin", tgBotApi.RemoveTgUploadAdmin)
	private.GET("getTgUploadApplicationList", tgBotApi.GetTgUploadApplicationList)
	private.PUT("reviewTgUploadApplication", tgBotApi.ReviewTgUploadApplication)
	private.GET("getTgWarehouseList", tgBotApi.GetTgWarehouseList)
	private.POST("createTgWarehouse", tgBotApi.CreateTgWarehouse)
	private.PUT("updateTgWarehouse", tgBotApi.UpdateTgWarehouse)
	private.POST("verifyTgWarehouse", tgBotApi.VerifyTgWarehouse)
	private.DELETE("deleteTgWarehouse", tgBotApi.DeleteTgWarehouse)
	private.GET("getTgResourceList", tgBotApi.GetTgResourceList)
	private.GET("getTgResource", tgBotApi.GetTgResource)
	private.PUT("updateTgResource", tgBotApi.UpdateTgResource)
	private.DELETE("deleteTgResource", tgBotApi.DeleteTgResource)
	private.GET("getTgShareList", tgBotApi.GetTgShareList)
	private.POST("createTgShare", tgBotApi.CreateTgShare)
	private.PUT("updateTgShare", tgBotApi.UpdateTgShare)
	private.POST("resetTgShare", tgBotApi.ResetTgShare)
	private.DELETE("deleteTgShare", tgBotApi.DeleteTgShare)
	private.GET("getTgDeliveryList", tgBotApi.GetTgDeliveryList)
	private.DELETE("deleteTgDelivery", tgBotApi.DeleteTgDelivery)
	r.InitPublishRouter(private)
	r.InitUploadRouter(private)
	private.GET("getTgUploadTaskList", tgBotApi.GetTgUploadTaskList)
	private.GET("getTgUploadKeyList", tgBotApi.GetTgUploadKeyList)
	private.GET("getTgUploadCallList", tgBotApi.GetTgUploadCallList)
	private.POST("createTgUploadKey", tgBotApi.CreateTgUploadKey)
	private.DELETE("revokeTgUploadKey", tgBotApi.RevokeTgUploadKey)
	private.GET("getTgBotEndpoint", tgBotApi.GetTgBotEndpoint)
}

func (r *TgBotRouter) InitInternalUploads(group *gin.RouterGroup) {
	group.Use(tgBotApi.UploadAuth)
	r.InitUploadRouter(group)
}
func (r *TgBotRouter) InitUploadRouter(group *gin.RouterGroup) {
	group.POST("createTgUploadTask", tgBotApi.CreateTgUploadTask)
	group.POST("importTgMessages", tgBotApi.ImportTgMessages)
	group.POST("uploadTgFileChunk", tgBotApi.UploadTgFileChunk)
	group.POST("completeTgUploadTask", tgBotApi.CompleteTgUploadTask)
	group.POST("retryTgUploadTask", tgBotApi.RetryTgUploadTask)
	group.POST("cancelTgUploadTask", tgBotApi.CancelTgUploadTask)
	group.GET("getTgUploadTask", tgBotApi.GetTgUploadTask)
}
