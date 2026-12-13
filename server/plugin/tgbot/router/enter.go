package router

import "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/api"

var (
	RouterGroupApp = new(RouterGroup)
	tgBotApi       = &api.ApiGroupApp.TgBotApi
)

type RouterGroup struct {
	TgBotRouter
}
