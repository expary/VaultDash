package api

import (
	common "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	_ "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	_ "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
)

// GetTgBotGroupList 获取已核验的群聊和频道
// @Tags TgBot
// @Summary 查看本人 Bot 上次核验通过的群聊和频道
// @Security ApiKeyAuth
// @Produce application/json
// @Param id query int true "本地记录 ID"
// @Success 200 {object} response.Response{data=[]model.TgBotGroup}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgBotGroupList [get]
func (a *TgBotApi) GetTgBotGroupList(c *gin.Context) {
	var in common.GetById
	if c.ShouldBindQuery(&in) != nil || in.ID <= 0 {
		response.FailWithMessage("请选择 Bot", c)
		return
	}
	groups, err := tgBotService.GetTgBotGroupList(c.Request.Context(), utils.GetUserID(c), in.Uint())
	groupResponse(c, groups, err)
}

// VerifyTgBotGroup 核验 Bot 所在群聊或频道
// @Tags TgBot
// @Summary 通过 ID 或公开用户名核验本人 Bot 的群聊或频道身份和权限
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body request.VerifyTgBotGroupReq true "本地记录 ID 和群聊或频道 ID 或 @用户名"
// @Success 200 {object} response.Response{data=response.TgBotGroupResult}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/verifyTgBotGroup [post]
func (a *TgBotApi) VerifyTgBotGroup(c *gin.Context) {
	var in request.VerifyTgBotGroupReq
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请填写群聊或频道 ID 或公开用户名", c)
		return
	}
	result, err := tgBotService.VerifyTgBotGroup(c.Request.Context(), utils.GetUserID(c), in.ID, in.Chat)
	groupResponse(c, result, err)
}

// SyncTgBotGroups 同步 Bot 群聊和频道
// @Tags TgBot
// @Summary 同步本人 Bot 的群聊与频道资料、头像、人数和权限
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body common.GetById true "本地记录 ID"
// @Success 200 {object} response.Response{data=response.TgBotGroupResult}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/syncTgBotGroups [post]
func (a *TgBotApi) SyncTgBotGroups(c *gin.Context) {
	var in common.GetById
	if c.ShouldBindJSON(&in) != nil || in.ID <= 0 {
		response.FailWithMessage("请选择 Bot", c)
		return
	}
	result, err := tgBotService.SyncTgBotGroups(c.Request.Context(), utils.GetUserID(c), in.Uint())
	groupResponse(c, result, err)
}

func groupResponse(c *gin.Context, data any, err error) {
	c.Header("Cache-Control", "no-store")
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithData(data, c)
}
