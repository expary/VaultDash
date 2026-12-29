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

func listFiles[T any](c *gin.Context, query func(context.Context, uint, request.TgFileSearch) ([]T, int64, error)) {
	var search request.TgFileSearch
	search.Page, search.PageSize = 1, 10
	if c.ShouldBindQuery(&search) != nil || !search.Valid() || search.StartCreatedAt != nil && search.EndCreatedAt != nil && search.StartCreatedAt.After(*search.EndCreatedAt) {
		response.FailWithMessage("分页或筛选条件有误", c)
		return
	}
	rows, total, err := query(c.Request.Context(), utils.GetUserID(c), search)
	groupResponse(c, response.PageResult{List: rows, Total: total, Page: search.Page, PageSize: search.PageSize}, err)
}

// GetTgFileConfig 查询 Bot 文件管理设置与运行状态
// @Tags TgBot
// @Summary 查询 Bot 文件管理设置与运行状态
// @Security ApiKeyAuth
// @Produce application/json
// @Param botRecordId query int true "Bot 本地记录 ID" minimum(1)
// @Success 200 {object} response.Response{data=model.TgFileConfig}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgFileConfig [get]
func (a *TgBotApi) GetTgFileConfig(c *gin.Context) {
	var in struct {
		ID uint `form:"botRecordId" binding:"required"`
	}
	if c.ShouldBindQuery(&in) != nil {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	data, err := tgBotService.GetTgFileConfig(c.Request.Context(), utils.GetUserID(c), in.ID)
	groupResponse(c, data, err)
}

// UpdateTgFileConfig 保存 Bot 文件管理设置并更新接收状态
// @Tags TgBot
// @Summary 保存 Bot 文件管理设置并更新接收状态
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body request.TgFileConfigReq true "保存 Bot 文件管理设置并更新接收状态"
// @Success 200 {object} response.Response{data=model.TgFileConfig}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/updateTgFileConfig [put]
func (a *TgBotApi) UpdateTgFileConfig(c *gin.Context) {
	var in request.TgFileConfigReq
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	data, err := tgBotService.UpdateTgFileConfig(c.Request.Context(), utils.GetUserID(c), in)
	groupResponse(c, data, err)
}

// GetTgUploadApplicationList 查询指定 Bot 的待审上传申请
// @Tags TgBot
// @Summary 分页查询本人 Bot 的待审上传申请
// @Security ApiKeyAuth
// @Produce application/json
// @Param botRecordId query int true "Bot 本地记录 ID" minimum(1)
// @Param page query int false "页码" default(1) minimum(1) maximum(1000000)
// @Param pageSize query int false "页大小" default(10) minimum(1) maximum(100)
// @Param keyword query string false "姓名、用户名或用户 ID" maxlength(64)
// @Success 200 {object} response.Response{data=response.PageResult{list=[]model.TgUploadApplication}}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgUploadApplicationList [get]
func (a *TgBotApi) GetTgUploadApplicationList(c *gin.Context) {
	listFiles(c, tgBotService.GetTgUploadApplicationList)
}

// ReviewTgUploadApplication 审核上传申请，仅允许时通知申请人
// @Tags TgBot
// @Summary 允许或拒绝指定 Bot 的上传申请并返回当前管理员名单
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body request.ReviewTgUploadApplicationReq true "申请 ID、Bot 本地记录 ID 和审批决定"
// @Success 200 {object} response.Response{data=response.TgUploadReview}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/reviewTgUploadApplication [put]
func (a *TgBotApi) ReviewTgUploadApplication(c *gin.Context) {
	var in request.ReviewTgUploadApplicationReq
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请检查申请和审批决定", c)
		return
	}
	data, err := tgBotService.ReviewTgUploadApplication(c.Request.Context(), utils.GetUserID(c), in)
	groupResponse(c, data, err)
}

// GetTgWarehouseList 分页查询本人的文件仓库
// @Tags TgBot
// @Summary 分页查询本人的文件仓库
// @Security ApiKeyAuth
// @Produce application/json
// @Param page query int false "页码" default(1) minimum(1) maximum(1000000)
// @Param pageSize query int false "页大小" default(10) minimum(1) maximum(100)
// @Param keyword query string false "仓库名、群组 ID 或仓库编号" maxlength(64)
// @Param botRecordId query int false "Bot 本地记录 ID" minimum(1)
// @Param status query string false "仓库状态" Enums(enabled,disabled)
// @Param startCreatedAt query string false "创建时间起点，RFC 3339" format(date-time)
// @Param endCreatedAt query string false "创建时间终点，RFC 3339" format(date-time)
// @Success 200 {object} response.Response{data=response.PageResult{list=[]response.TgWarehouseInfo}}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgWarehouseList [get]
func (a *TgBotApi) GetTgWarehouseList(c *gin.Context) {
	listFiles(c, tgBotService.GetTgWarehouseList)
}

// CreateTgWarehouse 核验并绑定 Bot 私密群组
// @Tags TgBot
// @Summary 核验并绑定 Bot 私密群组
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body request.TgWarehouseReq true "核验并绑定 Bot 私密群组"
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/createTgWarehouse [post]
func (a *TgBotApi) CreateTgWarehouse(c *gin.Context) {
	var in request.TgWarehouseReq
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	finish(c, tgBotService.CreateTgWarehouse(c.Request.Context(), utils.GetUserID(c), in))
}

// UpdateTgWarehouse 更新文件仓库名称或启用状态
// @Tags TgBot
// @Summary 更新文件仓库名称或启用状态
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body request.TgWarehouseReq true "更新文件仓库名称或启用状态"
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/updateTgWarehouse [put]
func (a *TgBotApi) UpdateTgWarehouse(c *gin.Context) {
	var in request.TgWarehouseReq
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	finish(c, tgBotService.UpdateTgWarehouse(c.Request.Context(), utils.GetUserID(c), in))
}

// VerifyTgWarehouse 重新核验文件仓库权限
// @Tags TgBot
// @Summary 重新核验文件仓库权限
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body common.GetById true "本地记录 ID"
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/verifyTgWarehouse [post]
func (a *TgBotApi) VerifyTgWarehouse(c *gin.Context) {
	var in common.GetById
	if c.ShouldBindJSON(&in) != nil || in.ID <= 0 {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	finish(c, tgBotService.VerifyTgWarehouse(c.Request.Context(), utils.GetUserID(c), in.Uint()))
}

// DeleteTgWarehouse 解绑空仓库，保留 Telegram 消息
// @Tags TgBot
// @Summary 解绑空仓库，保留 Telegram 消息
// @Security ApiKeyAuth
// @Produce application/json
// @Param id query int true "本地记录 ID" minimum(1)
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/deleteTgWarehouse [delete]
func (a *TgBotApi) DeleteTgWarehouse(c *gin.Context) {
	var in common.GetById
	if c.ShouldBindQuery(&in) != nil || in.ID <= 0 {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	finish(c, tgBotService.DeleteTgWarehouse(c.Request.Context(), utils.GetUserID(c), in.Uint()))
}

// GetTgResourceList 分页查询本人的资源合集
// @Tags TgBot
// @Summary 分页查询本人的资源合集
// @Security ApiKeyAuth
// @Produce application/json
// @Param page query int false "页码" default(1) minimum(1) maximum(1000000)
// @Param pageSize query int false "页大小" default(10) minimum(1) maximum(100)
// @Param keyword query string false "标题、描述或资源编号" maxlength(64)
// @Param botRecordId query int false "Bot 本地记录 ID" minimum(1)
// @Param status query string false "合集状态" Enums(draft,ready,paused)
// @Param startCreatedAt query string false "创建时间起点，RFC 3339" format(date-time)
// @Param endCreatedAt query string false "创建时间终点，RFC 3339" format(date-time)
// @Param warehouseId query int false "仓库编号" minimum(1)
// @Param resourceId query int false "资源编号" minimum(1)
// @Param kind query string false "文件类型" Enums(document,photo,video,audio,voice,video_note,animation,text)
// @Success 200 {object} response.Response{data=response.PageResult{list=[]response.TgResourceInfo}}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgResourceList [get]
func (a *TgBotApi) GetTgResourceList(c *gin.Context) {
	listFiles(c, tgBotService.GetTgResourceList)
}

// GetTgResource 获取合集内容、顺序和分享链接
// @Tags TgBot
// @Summary 获取合集内容、顺序和分享链接
// @Security ApiKeyAuth
// @Produce application/json
// @Param id query int true "本地记录 ID" minimum(1)
// @Success 200 {object} response.Response{data=response.TgResourceDetail}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgResource [get]
func (a *TgBotApi) GetTgResource(c *gin.Context) {
	var in common.GetById
	if c.ShouldBindQuery(&in) != nil || in.ID <= 0 {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	data, err := tgBotService.GetTgResource(c.Request.Context(), utils.GetUserID(c), in.Uint())
	groupResponse(c, data, err)
}

// UpdateTgResource 更新合集资料或按版本调整目录顺序
// @Tags TgBot
// @Summary 更新合集资料或按版本调整目录顺序
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body request.UpdateTgResourceReq true "更新合集资料或按版本调整目录顺序"
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/updateTgResource [put]
func (a *TgBotApi) UpdateTgResource(c *gin.Context) {
	var in request.UpdateTgResourceReq
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	finish(c, tgBotService.UpdateTgResource(c.Request.Context(), utils.GetUserID(c), in))
}

// DeleteTgResource 删除本地合集与分享，保留 Telegram 原件
// @Tags TgBot
// @Summary 删除本地合集与分享，保留 Telegram 原件
// @Security ApiKeyAuth
// @Produce application/json
// @Param id query int false "单条记录 ID，与 ids 二选一" minimum(1)
// @Param ids query []int false "批量记录 ID，最多 100 条，与 id 二选一" collectionFormat(multi)
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Description 仅删除本地资源目录及全部关联分享，保留 Telegram 仓库和私聊消息。批量在同一事务内完成，任一条无权操作、缺失或仍有未完成的追加时整批回滚。兼容清理旧版待删除记录。
// @Router /tgBot/deleteTgResource [delete]
func (a *TgBotApi) DeleteTgResource(c *gin.Context) {
	var in request.TgFileDeleteReq
	if c.ShouldBindQuery(&in) != nil {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	finish(c, tgBotService.DeleteTgResource(c.Request.Context(), utils.GetUserID(c), in.RecordIDs()...))
}

// GetTgShareList 分页查询本人的分享链接
// @Tags TgBot
// @Summary 分页查询本人的分享链接
// @Security ApiKeyAuth
// @Produce application/json
// @Param page query int false "页码" default(1) minimum(1) maximum(1000000)
// @Param pageSize query int false "页大小" default(10) minimum(1) maximum(100)
// @Param keyword query string false "资源标题、分享码或分享编号" maxlength(64)
// @Param botRecordId query int false "Bot 本地记录 ID" minimum(1)
// @Param status query string false "分享状态" Enums(enabled,disabled,expired,exhausted)
// @Param startCreatedAt query string false "创建时间起点，RFC 3339" format(date-time)
// @Param endCreatedAt query string false "创建时间终点，RFC 3339" format(date-time)
// @Param resourceId query int false "资源编号" minimum(1)
// @Success 200 {object} response.Response{data=response.PageResult{list=[]response.TgShareListItem}}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgShareList [get]
func (a *TgBotApi) GetTgShareList(c *gin.Context) {
	listFiles(c, tgBotService.GetTgShareList)
}

// CreateTgShare 创建合集分享链接
// @Tags TgBot
// @Summary 创建合集分享链接
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body request.TgShareReq true "创建合集分享链接"
// @Success 200 {object} response.Response{data=response.TgShareInfo}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/createTgShare [post]
func (a *TgBotApi) CreateTgShare(c *gin.Context) {
	var in request.TgShareReq
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	data, err := tgBotService.CreateTgShare(c.Request.Context(), utils.GetUserID(c), in)
	groupResponse(c, data, err)
}

// UpdateTgShare 编辑合集分享规则
// @Tags TgBot
// @Summary 编辑合集分享规则
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body request.TgShareReq true "编辑合集分享规则"
// @Success 200 {object} response.Response{data=response.TgShareInfo}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/updateTgShare [put]
func (a *TgBotApi) UpdateTgShare(c *gin.Context) {
	var in request.TgShareReq
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	data, err := tgBotService.UpdateTgShare(c.Request.Context(), utils.GetUserID(c), in)
	groupResponse(c, data, err)
}

// ResetTgShare 重新生成分享码，旧链接失效
// @Tags TgBot
// @Summary 重新生成分享码，旧链接失效
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body common.GetById true "本地记录 ID"
// @Success 200 {object} response.Response{data=response.TgShareInfo}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/resetTgShare [post]
func (a *TgBotApi) ResetTgShare(c *gin.Context) {
	var in common.GetById
	if c.ShouldBindJSON(&in) != nil || in.ID <= 0 {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	data, err := tgBotService.ResetTgShare(c.Request.Context(), utils.GetUserID(c), in.Uint())
	groupResponse(c, data, err)
}

// DeleteTgShare 移除指定分享链接
// @Tags TgBot
// @Summary 移除指定分享链接
// @Security ApiKeyAuth
// @Produce application/json
// @Param id query int false "单条记录 ID，与 ids 二选一" minimum(1)
// @Param ids query []int false "批量记录 ID，最多 100 条，与 id 二选一" collectionFormat(multi)
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/deleteTgShare [delete]
func (a *TgBotApi) DeleteTgShare(c *gin.Context) {
	var in request.TgFileDeleteReq
	if c.ShouldBindQuery(&in) != nil {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	finish(c, tgBotService.DeleteTgShare(c.Request.Context(), utils.GetUserID(c), in.RecordIDs()...))
}

// DeleteTgDelivery 删除已结束的领取记录，保留领取凭据与统计
// @Tags TgBot
// @Summary 删除已结束的领取记录，保留领取凭据与统计
// @Security ApiKeyAuth
// @Produce application/json
// @Param id query int false "单条记录 ID，与 ids 二选一" minimum(1)
// @Param ids query []int false "批量记录 ID，最多 100 条，与 id 二选一" collectionFormat(multi)
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/deleteTgDelivery [delete]
func (a *TgBotApi) DeleteTgDelivery(c *gin.Context) {
	var in request.TgFileDeleteReq
	if c.ShouldBindQuery(&in) != nil {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	finish(c, tgBotService.DeleteTgDelivery(c.Request.Context(), utils.GetUserID(c), in.RecordIDs()...))
}

// GetTgDeliveryList 按用户和分享链接分页查询最新领取进度
// @Tags TgBot
// @Summary 按用户和分享链接分页查询最新领取进度
// @Security ApiKeyAuth
// @Produce application/json
// @Param page query int false "页码" default(1) minimum(1) maximum(1000000)
// @Param pageSize query int false "页大小" default(10) minimum(1) maximum(100)
// @Param keyword query string false "资源标题、领取人 ID、分享码或记录编号" maxlength(64)
// @Param botRecordId query int false "Bot 本地记录 ID" minimum(1)
// @Param status query string false "领取状态" Enums(queued,sending,partial,success,failed)
// @Param startCreatedAt query string false "创建时间起点，RFC 3339" format(date-time)
// @Param endCreatedAt query string false "创建时间终点，RFC 3339" format(date-time)
// @Param resourceId query int false "资源编号" minimum(1)
// @Success 200 {object} response.Response{data=response.PageResult{list=[]response.TgDeliveryInfo}}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgDeliveryList [get]
func (a *TgBotApi) GetTgDeliveryList(c *gin.Context) {
	listFiles(c, tgBotService.GetTgDeliveryList)
}

// GetTgUploadInvite 读取本人的 Bot 上传加入码
// @Tags TgBot
// @Summary 读取本人的 Bot 上传加入码
// @Security ApiKeyAuth
// @Produce application/json
// @Param botRecordId query int true "Bot 本地记录 ID" minimum(1)
// @Success 200 {object} response.Response{data=response.TgUploadInviteCode}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgUploadInvite [get]
func (a *TgBotApi) GetTgUploadInvite(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	var in request.TgUploadInviteReq
	if c.ShouldBindQuery(&in) != nil {
		response.FailWithMessage("请检查 Bot 编号", c)
		return
	}
	data, err := tgBotService.UploadInvite(c.Request.Context(), utils.GetUserID(c), in.BotRecordID, false)
	groupResponse(c, data, err)
}

// ResetTgUploadInvite 更换本人的 Bot 上传加入码
// @Tags TgBot
// @Summary 更换本人的 Bot 上传加入码，旧码立即失效
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body request.TgUploadInviteReq true "Bot 本地记录 ID"
// @Success 200 {object} response.Response{data=response.TgUploadInviteCode}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/resetTgUploadInvite [post]
func (a *TgBotApi) ResetTgUploadInvite(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	var in request.TgUploadInviteReq
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请检查 Bot 编号", c)
		return
	}
	data, err := tgBotService.UploadInvite(c.Request.Context(), utils.GetUserID(c), in.BotRecordID, true)
	groupResponse(c, data, err)
}

// RemoveTgUploadAdmin 立即移除指定 Bot 的上传管理员
// @Tags TgBot
// @Summary 立即移除指定 Bot 的上传管理员
// @Security ApiKeyAuth
// @Produce application/json
// @Param botRecordId query int true "Bot 本地记录 ID" minimum(1)
// @Param userId query string true "Telegram 用户数字 ID" maxlength(20)
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/removeTgUploadAdmin [delete]
func (a *TgBotApi) RemoveTgUploadAdmin(c *gin.Context) {
	var in request.RemoveTgUploadAdminReq
	if c.ShouldBindQuery(&in) != nil {
		response.FailWithMessage("请检查 Bot 和用户编号", c)
		return
	}
	finish(c, tgBotService.RemoveTgUploadAdmin(c.Request.Context(), utils.GetUserID(c), in))
}
