package api

import (
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	_ "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
)

// GetTgDashboard 查询本人 Telegram 运营看板
// @Tags TgBot
// @Summary 查询本人 Bot、频道、资源、领取、发布汇总及近 30 天趋势
// @Security ApiKeyAuth
// @Produce application/json
// @Param botRecordId query int false "本地 Bot 编号，省略或 0 表示全部"
// @Success 200 {object} response.Response{data=response.TgDashboard}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgDashboard [get]
func (a *TgBotApi) GetTgDashboard(c *gin.Context) {
	var q request.TgDashboardQuery
	if c.ShouldBindQuery(&q) != nil {
		response.FailWithMessage("请选择有效的 Bot", c)
		return
	}
	data, err := tgBotService.GetTgDashboard(c.Request.Context(), utils.GetUserID(c), q)
	groupResponse(c, data, err)
}

// SyncTgDashboardChannel 更新单个频道的人数和已知主帖数据
// @Tags TgBot
// @Summary 仅同步本人 Bot 已核验频道的订阅数与最近 100 条已知主帖指标
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body request.TgDashboardSync true "本地 Bot 编号和频道 ID"
// @Success 200 {object} response.Response{data=response.TgDashboardSyncResult}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/syncTgDashboardChannel [post]
func (a *TgBotApi) SyncTgDashboardChannel(c *gin.Context) {
	var q request.TgDashboardSync
	if c.ShouldBindJSON(&q) != nil {
		response.FailWithMessage("请选择要同步的频道", c)
		return
	}
	data, err := tgBotService.SyncTgDashboardChannel(c.Request.Context(), utils.GetUserID(c), q)
	groupResponse(c, data, err)
}
