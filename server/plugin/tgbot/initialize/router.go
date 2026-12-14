package initialize

import (
	"context"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/router"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func Router(engine *gin.Engine, path string) error {
	// 路由对外开放前先完成密钥加载，避免密钥缺失时写入无法读取的记录。
	tgBotService, err := service.NewTgBotService(global.GVA_DB)
	if err != nil {
		return err
	}
	service.ServiceGroupApp.TgBotService = *tgBotService
	private := engine.Group(global.GVA_CONFIG.System.RouterPrefix).Group(path)
	private.Use(middleware.JWTAuth(), middleware.CasbinHandler())
	router.RouterGroupApp.InitTgBotRouter(private)
	go tgBotService.RunFileReceivers(context.Background())
	go tgBotService.RunUploadTasks(context.Background())
	go tgBotService.RunPublishTasks(context.Background())
	if err := startInternalUpload(context.Background()); err != nil {
		global.GVA_LOG.Error("内网上传入口未启用", zap.Error(err))
	}
	return nil
}
