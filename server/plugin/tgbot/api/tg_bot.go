package api

import (
	common "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	_ "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
)

type TgBotApi struct{}

// GetTgBotPublicKey 获取 Bot 加密公钥
// @Tags TgBot
// @Summary 获取 Bot Token 加密公钥（Base64）
// @Security ApiKeyAuth
// @Produce application/json
// @Success 200 {object} response.Response{data=string}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgBotPublicKey [get]
func (a *TgBotApi) GetTgBotPublicKey(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	response.OkWithData(tgBotService.GetTgBotPublicKey(), c)
}

// GetTgBotList 分页获取暂存的 Bot
// @Tags TgBot
// @Summary 分页搜索当前用户暂存的 Bot
// @Security ApiKeyAuth
// @Produce application/json
// @Param page query int false "页码" default(1) minimum(1) maximum(1000000)
// @Param pageSize query int false "页大小" default(10) minimum(1) maximum(100)
// @Param keyword query string false "Telegram 名称、用户名、别名、Bot ID 或备注" maxlength(64)
// @Success 200 {object} response.Response{data=response.PageResult{list=[]model.TgBot}}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgBotList [get]
func (a *TgBotApi) GetTgBotList(c *gin.Context) {
	pageInfo := request.TgBotSearch{PageInfo: common.PageInfo{Page: 1, PageSize: 10}}
	if err := c.ShouldBindQuery(&pageInfo); err != nil || !pageInfo.Valid() {
		response.FailWithMessage("分页或搜索参数有误", c)
		return
	}
	list, total, err := tgBotService.GetTgBotList(c.Request.Context(), utils.GetUserID(c), pageInfo)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.OkWithDetailed(response.PageResult{
		List:     list,
		Total:    total,
		Page:     pageInfo.Page,
		PageSize: pageInfo.PageSize,
	}, "获取成功", c)
}

// CheckTgBot 检测 Bot 并同步资料
// @Tags TgBot
// @Summary 检测本人 Bot 并同步资料、头像及功能状态
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body common.GetById true "记录 ID"
// @Success 200 {object} response.Response{data=model.TgBotHealth}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/checkTgBot [post]
func (a *TgBotApi) CheckTgBot(c *gin.Context) {
	var in common.GetById
	if c.ShouldBindJSON(&in) != nil || in.ID <= 0 {
		response.FailWithMessage("请选择要检测的 Bot", c)
		return
	}
	result, err := tgBotService.CheckTgBot(c.Request.Context(), utils.GetUserID(c), in.Uint())
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.OkWithData(result, c)
}

// CreateTgBot 暂存 Bot
// @Tags TgBot
// @Summary 暂存 Bot，必须提供加密 Token
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body request.TgBotInfo true "Bot 信息"
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/createTgBot [post]
func (a *TgBotApi) CreateTgBot(c *gin.Context) {
	var in request.TgBotInfo
	if c.ShouldBindJSON(&in) != nil || in.SealedToken == "" {
		response.FailWithMessage("请检查名称、备注和 Token", c)
		return
	}
	finish(c, tgBotService.CreateTgBot(c.Request.Context(), utils.GetUserID(c), in))
}

// UpdateTgBot 编辑 Bot
// @Tags TgBot
// @Summary 编辑 Bot，未传加密 Token 时保留原值
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body request.UpdateTgBotReq true "Bot 信息"
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/updateTgBot [put]
func (a *TgBotApi) UpdateTgBot(c *gin.Context) {
	var in request.UpdateTgBotReq
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请检查 Bot 信息", c)
		return
	}
	finish(c, tgBotService.UpdateTgBot(c.Request.Context(), utils.GetUserID(c), in.ID, in.TgBotInfo))
}

// DeleteTgBot 移除 Bot
// @Tags TgBot
// @Summary 移除当前用户的 Bot 记录及密文
// @Security ApiKeyAuth
// @Produce application/json
// @Param id query int true "本地记录 ID" minimum(1)
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/deleteTgBot [delete]
func (a *TgBotApi) DeleteTgBot(c *gin.Context) {
	var in common.GetById
	if c.ShouldBindQuery(&in) != nil || in.ID <= 0 {
		response.FailWithMessage("请选择要移除的 Bot", c)
		return
	}
	finish(c, tgBotService.DeleteTgBot(c.Request.Context(), utils.GetUserID(c), in.Uint()))
}

func finish(c *gin.Context, err error) {
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.Ok(c)
}
