import service from '@/utils/request'

// @Tags TgBot
// @Summary 获取 Bot 加密公钥
// @Security ApiKeyAuth
// @Router /tgBot/getTgBotPublicKey [get]
export const getTgBotPublicKey = () => {
  return service({
    url: '/tgBot/getTgBotPublicKey',
    method: 'get',
    donNotShowLoading: true
  })
}

// @Tags TgBot
// @Summary 分页获取暂存的 Bot
// @Security ApiKeyAuth
// @Router /tgBot/getTgBotList [get]
export const getTgBotList = (params) => {
  return service({
    url: '/tgBot/getTgBotList',
    method: 'get',
    params,
    donNotShowLoading: true
  })
}

// @Tags TgBot
// @Summary 暂存 Bot
// @Security ApiKeyAuth
// @Router /tgBot/createTgBot [post]
export const createTgBot = (data) => {
  return service({
    url: '/tgBot/createTgBot',
    method: 'post',
    data,
    donNotShowLoading: true
  })
}

// @Tags TgBot
// @Summary 编辑 Bot
// @Security ApiKeyAuth
// @Router /tgBot/updateTgBot [put]
export const updateTgBot = (data) => {
  return service({
    url: '/tgBot/updateTgBot',
    method: 'put',
    data,
    donNotShowLoading: true
  })
}

// @Tags TgBot
// @Summary 移除 Bot
// @Security ApiKeyAuth
// @Router /tgBot/deleteTgBot [delete]
export const deleteTgBot = (params) => {
  return service({
    url: '/tgBot/deleteTgBot',
    method: 'delete',
    params
  })
}

// @Tags TgBot
// @Summary 检测 Bot 并同步资料
// @Security ApiKeyAuth
// @Router /tgBot/checkTgBot [post]
export const checkTgBot = (data) => {
  return service({
    url: '/tgBot/checkTgBot',
    method: 'post',
    data,
    timeout: 12000,
    donNotShowLoading: true
  })
}

// @Tags TgBot
// @Summary 获取已核验的群聊和频道
// @Security ApiKeyAuth
// @Router /tgBot/getTgBotGroupList [get]
export const getTgBotGroupList = (params) => {
  return service({
    url: '/tgBot/getTgBotGroupList',
    method: 'get',
    params,
    donNotShowLoading: true
  })
}

// @Tags TgBot
// @Summary 核验 Bot 所在群聊或频道
// @Security ApiKeyAuth
// @Router /tgBot/verifyTgBotGroup [post]
export const verifyTgBotGroup = (data) => {
  return service({
    url: '/tgBot/verifyTgBotGroup',
    method: 'post',
    data,
    timeout: 20000,
    donNotShowLoading: true
  })
}

// @Tags TgBot
// @Summary 同步 Bot 群聊和频道
// @Security ApiKeyAuth
// @Router /tgBot/syncTgBotGroups [post]
export const syncTgBotGroups = (data) => {
  return service({
    url: '/tgBot/syncTgBotGroups',
    method: 'post',
    data,
    timeout: 20000,
    donNotShowLoading: true
  })
}
