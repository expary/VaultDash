package api

import (
	"context"
	common "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	_ "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	_ "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
)

func publishWrite[T any](c *gin.Context, fn func(context.Context, uint, T) error) {
	var in T
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请检查发布参数", c)
		return
	}
	finish(c, fn(c.Request.Context(), utils.GetUserID(c), in))
}
func publishDelete(c *gin.Context, fn func(context.Context, uint, uint) error) {
	var in common.GetById
	if c.ShouldBindQuery(&in) != nil || in.ID <= 0 {
		response.FailWithMessage("请检查记录 ID", c)
		return
	}
	finish(c, fn(c.Request.Context(), utils.GetUserID(c), in.Uint()))
}

// GetTgPublishResourceList 分页查询本人 Bot 的可发布合集
// @Tags TgBot
// @Summary 分页查询本人 Bot 的可发布合集
// @Security ApiKeyAuth
// @Produce application/json
// @Param page query int false "页码" minimum(1) default(1)
// @Param pageSize query int false "每页条数" minimum(1) maximum(100) default(10)
// @Param keyword query string false "关键词" maxlength(64)
// @Param botRecordId query int false "Bot 本地记录 ID"
// @Param startCreatedAt query string false "起始时间 RFC3339"
// @Param endCreatedAt query string false "结束时间 RFC3339"
// @Param status query string false "状态"
// @Success 200 {object} response.Response{data=response.PageResult{list=[]response.TgPublishResource}}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgPublishResourceList [get]
func (a *TgBotApi) GetTgPublishResourceList(c *gin.Context) {
	listFiles(c, tgBotService.GetTgPublishResourceList)
}

// GetTgPublishCategoryList 分页查询本人 Bot 的资源分类
// @Tags TgBot
// @Summary 分页查询本人 Bot 的资源分类
// @Security ApiKeyAuth
// @Produce application/json
// @Param page query int false "页码" minimum(1) default(1)
// @Param pageSize query int false "每页条数" minimum(1) maximum(100) default(10)
// @Param keyword query string false "关键词" maxlength(64)
// @Param botRecordId query int false "Bot 本地记录 ID"
// @Param startCreatedAt query string false "起始时间 RFC3339"
// @Param endCreatedAt query string false "结束时间 RFC3339"
// @Success 200 {object} response.Response{data=response.PageResult{list=[]model.TgPublishCategory}}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgPublishCategoryList [get]
func (a *TgBotApi) GetTgPublishCategoryList(c *gin.Context) {
	listFiles(c, tgBotService.GetTgPublishCategoryList)
}

// SaveTgPublishCategory 新增或编辑资源分类
// @Tags TgBot
// @Summary 新增或编辑资源分类
// @Security ApiKeyAuth
// @Produce application/json
// @Accept application/json
// @Param data body request.TgPublishCategoryReq true "新增或编辑资源分类"
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/saveTgPublishCategory [put]
func (a *TgBotApi) SaveTgPublishCategory(c *gin.Context) {
	publishWrite(c, tgBotService.SaveTgPublishCategory)
}

// DeleteTgPublishCategory 删除未被使用的资源分类
// @Tags TgBot
// @Summary 删除未被使用的资源分类
// @Security ApiKeyAuth
// @Produce application/json
// @Param id query int true "本地记录 ID" minimum(1)
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/deleteTgPublishCategory [delete]
func (a *TgBotApi) DeleteTgPublishCategory(c *gin.Context) {
	publishDelete(c, tgBotService.DeleteTgPublishCategory)
}

// GetTgPublishTargetList 分页查询本人 Bot 的发布目标
// @Tags TgBot
// @Summary 分页查询本人 Bot 的发布目标
// @Security ApiKeyAuth
// @Produce application/json
// @Param page query int false "页码" minimum(1) default(1)
// @Param pageSize query int false "每页条数" minimum(1) maximum(100) default(10)
// @Param keyword query string false "关键词" maxlength(64)
// @Param botRecordId query int false "Bot 本地记录 ID"
// @Param startCreatedAt query string false "起始时间 RFC3339"
// @Param endCreatedAt query string false "结束时间 RFC3339"
// @Param status query string false "状态"
// @Success 200 {object} response.Response{data=response.PageResult{list=[]model.TgPublishTarget}}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgPublishTargetList [get]
func (a *TgBotApi) GetTgPublishTargetList(c *gin.Context) {
	listFiles(c, tgBotService.GetTgPublishTargetList)
}

// SaveTgPublishTarget 新增或编辑发布目标
// @Tags TgBot
// @Summary 新增或编辑发布目标
// @Security ApiKeyAuth
// @Produce application/json
// @Accept application/json
// @Param data body request.TgPublishTargetReq true "新增或编辑发布目标"
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/saveTgPublishTarget [put]
func (a *TgBotApi) SaveTgPublishTarget(c *gin.Context) {
	publishWrite(c, tgBotService.SaveTgPublishTarget)
}

// DeleteTgPublishTarget 删除未被使用的发布目标
// @Tags TgBot
// @Summary 删除未被使用的发布目标
// @Security ApiKeyAuth
// @Produce application/json
// @Param id query int true "本地记录 ID" minimum(1)
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/deleteTgPublishTarget [delete]
func (a *TgBotApi) DeleteTgPublishTarget(c *gin.Context) {
	publishDelete(c, tgBotService.DeleteTgPublishTarget)
}

// GetTgPublishTemplateList 分页查询本人 Bot 的发布模板
// @Tags TgBot
// @Summary 分页查询本人 Bot 的发布模板
// @Security ApiKeyAuth
// @Produce application/json
// @Param page query int false "页码" minimum(1) default(1)
// @Param pageSize query int false "每页条数" minimum(1) maximum(100) default(10)
// @Param keyword query string false "关键词" maxlength(64)
// @Param botRecordId query int false "Bot 本地记录 ID"
// @Param startCreatedAt query string false "起始时间 RFC3339"
// @Param endCreatedAt query string false "结束时间 RFC3339"
// @Success 200 {object} response.Response{data=response.PageResult{list=[]model.TgPublishTemplate}}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgPublishTemplateList [get]
func (a *TgBotApi) GetTgPublishTemplateList(c *gin.Context) {
	listFiles(c, tgBotService.GetTgPublishTemplateList)
}

// SaveTgPublishTemplate 新增或编辑发布模板
// @Tags TgBot
// @Summary 新增或编辑发布模板
// @Security ApiKeyAuth
// @Produce application/json
// @Accept application/json
// @Param data body request.TgPublishTemplateReq true "新增或编辑发布模板"
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/saveTgPublishTemplate [put]
func (a *TgBotApi) SaveTgPublishTemplate(c *gin.Context) {
	publishWrite(c, tgBotService.SaveTgPublishTemplate)
}

// DeleteTgPublishTemplate 删除未被使用的发布模板
// @Tags TgBot
// @Summary 删除未被使用的发布模板
// @Security ApiKeyAuth
// @Produce application/json
// @Param id query int true "本地记录 ID" minimum(1)
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/deleteTgPublishTemplate [delete]
func (a *TgBotApi) DeleteTgPublishTemplate(c *gin.Context) {
	publishDelete(c, tgBotService.DeleteTgPublishTemplate)
}

// GetTgPublishRuleList 分页查询本人 Bot 的分发规则
// @Tags TgBot
// @Summary 分页查询本人 Bot 的分发规则
// @Description schedule 为按北京时间升序排列的每日发布时间与主帖数。空计划的自动规则沿用入库发布或脚本指定时间。
// @Security ApiKeyAuth
// @Produce application/json
// @Param page query int false "页码" minimum(1) default(1)
// @Param pageSize query int false "每页条数" minimum(1) maximum(100) default(10)
// @Param keyword query string false "关键词" maxlength(64)
// @Param botRecordId query int false "Bot 本地记录 ID"
// @Param startCreatedAt query string false "起始时间 RFC3339"
// @Param endCreatedAt query string false "结束时间 RFC3339"
// @Param status query string false "状态"
// @Success 200 {object} response.Response{data=response.PageResult{list=[]response.TgPublishRuleInfo}}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgPublishRuleList [get]
func (a *TgBotApi) GetTgPublishRuleList(c *gin.Context) {
	listFiles(c, tgBotService.GetTgPublishRuleList)
}

// SaveTgPublishRule 新增或编辑分发规则
// @Tags TgBot
// @Summary 新增或编辑分发规则
// @Description 每个目标可设置最多 24 个不同的北京时间 HH:mm，每个时点发布 1 至 1000 条主帖，回复不计数。关闭自动发布会清空 schedule。自动发布时省略 schedule 或传空数组沿用原有发布方式。
// @Security ApiKeyAuth
// @Produce application/json
// @Accept application/json
// @Param data body request.TgPublishRuleReq true "新增或编辑分发规则"
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/saveTgPublishRule [put]
func (a *TgBotApi) SaveTgPublishRule(c *gin.Context) { publishWrite(c, tgBotService.SaveTgPublishRule) }

// DeleteTgPublishRule 删除未被使用的分发规则
// @Tags TgBot
// @Summary 删除未被使用的分发规则
// @Security ApiKeyAuth
// @Produce application/json
// @Param id query int true "本地记录 ID" minimum(1)
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/deleteTgPublishRule [delete]
func (a *TgBotApi) DeleteTgPublishRule(c *gin.Context) {
	publishDelete(c, tgBotService.DeleteTgPublishRule)
}

// GetTgPublishTaskList 分页查询本人 Bot 的发布队列和记录
// @Tags TgBot
// @Summary 分页查询本人 Bot 的发布队列和记录
// @Security ApiKeyAuth
// @Produce application/json
// @Param page query int false "页码" minimum(1) default(1)
// @Param pageSize query int false "每页条数" minimum(1) maximum(100) default(10)
// @Param keyword query string false "关键词" maxlength(64)
// @Param botRecordId query int false "Bot 本地记录 ID"
// @Param startCreatedAt query string false "起始时间 RFC3339"
// @Param endCreatedAt query string false "结束时间 RFC3339"
// @Param status query string false "状态"
// @Param kind query string false "queue 只返回未结束任务"
// @Param resourceId query int false "合集 ID"
// @Success 200 {object} response.Response{data=response.PageResult{list=[]model.TgPublishTask}}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgPublishTaskList [get]
func (a *TgBotApi) GetTgPublishTaskList(c *gin.Context) {
	listFiles(c, tgBotService.GetTgPublishTaskList)
}

// PreviewTgPublish 预览合集分类、媒体和各发布目标
// @Tags TgBot
// @Summary 预览合集分类、媒体和各发布目标
// @Security ApiKeyAuth
// @Produce application/json
// @Accept application/json
// @Param data body request.TgPublishPreviewReq true "预览合集分类、媒体和各发布目标"
// @Success 200 {object} response.Response{data=response.TgPublishPreview}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/previewTgPublish [post]
func (a *TgBotApi) PreviewTgPublish(c *gin.Context) {
	var in request.TgPublishPreviewReq
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请检查发布参数", c)
		return
	}
	data, err := tgBotService.PreviewTgPublish(c.Request.Context(), utils.GetUserID(c), in)
	groupResponse(c, data, err)
}

// SaveTgPublishSelection 保存合集的发布编排
// @Tags TgBot
// @Summary 保存合集的发布编排
// @Security ApiKeyAuth
// @Produce application/json
// @Accept application/json
// @Param data body request.TgPublishSaveReq true "保存合集的发布编排"
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/saveTgPublishSelection [put]
func (a *TgBotApi) SaveTgPublishSelection(c *gin.Context) {
	publishWrite(c, tgBotService.SaveTgPublishSelection)
}

// SubmitTgPublish 按预览确认指定目标和发布时间
// @Tags TgBot
// @Summary 按预览确认指定目标和发布时间
// @Security ApiKeyAuth
// @Produce application/json
// @Accept application/json
// @Param data body request.TgPublishSubmitReq true "按预览确认指定目标和发布时间"
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/submitTgPublish [post]
func (a *TgBotApi) SubmitTgPublish(c *gin.Context) { publishWrite(c, tgBotService.SubmitTgPublish) }

// UpdateTgPublishTask 取消、重试发布任务或核对未确认的发送结果
// @Tags TgBot
// @Summary 取消、重试发布任务或核对未确认的发送结果
// @Security ApiKeyAuth
// @Produce application/json
// @Accept application/json
// @Param data body request.TgPublishAction true "使用任务列表当前的 version 操作，确认已发主帖时需填写首条消息的 messageId"
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/updateTgPublishTask [put]
func (a *TgBotApi) UpdateTgPublishTask(c *gin.Context) {
	publishWrite(c, tgBotService.UpdateTgPublishTask)
}

// GetTgPublishThumbnail 获取本人合集预览图的 JPEG 缩略图
// @Tags TgBot
// @Summary 获取本人合集预览图的 JPEG 缩略图
// @Security ApiKeyAuth
// @Produce application/json
// @Param id query int true "图片条目 ID" minimum(1)
// @Success 200 {object} response.Response{data=string}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgPublishThumbnail [get]
func (a *TgBotApi) GetTgPublishThumbnail(c *gin.Context) {
	var in common.GetById
	if c.ShouldBindQuery(&in) != nil || in.ID <= 0 {
		response.FailWithMessage("请检查图片 ID", c)
		return
	}
	data, err := tgBotService.GetTgPublishThumbnail(c.Request.Context(), utils.GetUserID(c), in.Uint())
	groupResponse(c, data, err)
}
