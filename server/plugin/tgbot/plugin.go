package tgbot

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/initialize"
	interfaces "github.com/flipped-aurora/gin-vue-admin/server/utils/plugin/v2"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

var _ interfaces.Plugin = (*plugin)(nil)
var Plugin = new(plugin)

type plugin struct{}

func init() { interfaces.Register(Plugin) }

func (p *plugin) RouterPath() string { return "tgBot" }

func (p *plugin) Register(engine *gin.Engine) {
	if err := initialize.Install(global.GVA_DB); err != nil {
		global.GVA_LOG.Error("Bot 管理初始化失败", zap.Error(err))
		return
	}
	if err := initialize.Router(engine, p.RouterPath()); err != nil {
		global.GVA_LOG.Error("Bot 管理路由初始化失败", zap.Error(err))
	}
}
