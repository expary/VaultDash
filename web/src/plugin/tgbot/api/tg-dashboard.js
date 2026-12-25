import service from '@/utils/request'

// @Tags TgBot
// @Summary 读取当前账号的 Telegram 业务汇总与频道快照
// @Security ApiKeyAuth
// @Router /tgBot/getTgDashboard [get]
export const getTgDashboard = (botRecordId) => service({
  url: '/tgBot/getTgDashboard', method: 'get', params: { botRecordId }, donNotShowLoading: true
})

// @Tags TgBot
// @Summary 同步已核验频道的订阅人数和主帖指标
// @Security ApiKeyAuth
// @Router /tgBot/syncTgDashboardChannel [post]
export const syncTgDashboardChannel = (botRecordId, chatId) => service({
  url: '/tgBot/syncTgDashboardChannel', method: 'post', data: { botRecordId, chatId },
  timeout: 26000, donNotShowLoading: true
})
