package initialize

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/router"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 独立监听器只开放七个上传动作，公网访问由显式启用的本机代理转发并传递真实来源。
func startInternalUpload(ctx context.Context) error {
	address := os.Getenv("VAULTDASH_TG_UPLOAD_LISTEN")
	if address == "" {
		return nil
	}
	addr, err := netip.ParseAddrPort(address)
	if err != nil || addr.Port() == 0 || (!addr.Addr().IsPrivate() && !addr.Addr().IsLoopback()) {
		return errors.New("上传监听器仅允许本机或内网 IP")
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	engine := gin.New()
	engine.Use(gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, _ any) { c.AbortWithStatus(http.StatusInternalServerError) }))
	router.RouterGroupApp.InitInternalUploads(engine.Group("/tgBot"))
	srv := &http.Server{Handler: engine, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 5 * time.Minute, WriteTimeout: 6 * time.Minute, IdleTimeout: time.Minute, MaxHeaderBytes: 32 << 10}
	go func() {
		if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			global.GVA_LOG.Error("内网上传服务停止", zap.Error(err))
		}
	}()
	context.AfterFunc(ctx, func() { _ = srv.Close() })
	return nil
}
