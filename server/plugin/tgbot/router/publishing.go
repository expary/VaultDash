package router

import "github.com/gin-gonic/gin"

func (r *TgBotRouter) InitPublishRouter(private *gin.RouterGroup) {
	private.GET("getTgPublishResourceList", tgBotApi.GetTgPublishResourceList)
	private.GET("getTgPublishCategoryList", tgBotApi.GetTgPublishCategoryList)
	private.PUT("saveTgPublishCategory", tgBotApi.SaveTgPublishCategory)
	private.DELETE("deleteTgPublishCategory", tgBotApi.DeleteTgPublishCategory)
	private.GET("getTgPublishTargetList", tgBotApi.GetTgPublishTargetList)
	private.PUT("saveTgPublishTarget", tgBotApi.SaveTgPublishTarget)
	private.DELETE("deleteTgPublishTarget", tgBotApi.DeleteTgPublishTarget)
	private.GET("getTgPublishTemplateList", tgBotApi.GetTgPublishTemplateList)
	private.PUT("saveTgPublishTemplate", tgBotApi.SaveTgPublishTemplate)
	private.DELETE("deleteTgPublishTemplate", tgBotApi.DeleteTgPublishTemplate)
	private.GET("getTgPublishRuleList", tgBotApi.GetTgPublishRuleList)
	private.PUT("saveTgPublishRule", tgBotApi.SaveTgPublishRule)
	private.DELETE("deleteTgPublishRule", tgBotApi.DeleteTgPublishRule)
	private.GET("getTgPublishTaskList", tgBotApi.GetTgPublishTaskList)
	private.POST("previewTgPublish", tgBotApi.PreviewTgPublish)
	private.PUT("saveTgPublishSelection", tgBotApi.SaveTgPublishSelection)
	private.POST("submitTgPublish", tgBotApi.SubmitTgPublish)
	private.PUT("updateTgPublishTask", tgBotApi.UpdateTgPublishTask)
	private.GET("getTgPublishThumbnail", tgBotApi.GetTgPublishThumbnail)
}
