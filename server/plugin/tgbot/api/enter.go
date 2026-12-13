package api

import "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/service"

var (
	ApiGroupApp  = new(ApiGroup)
	tgBotService = &service.ServiceGroupApp.TgBotService
)

type ApiGroup struct {
	TgBotApi
}
