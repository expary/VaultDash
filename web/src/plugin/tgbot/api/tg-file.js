import service from '@/utils/request'

// 与后端操作名逐一对应。查询和移除统一使用 URL 参数，不发送整条记录。
export function fileRequest(method, action, payload) {
  return service({
    url: '/tgBot/' + action,
    method,
    [method === 'get' || method === 'delete' ? 'params' : 'data']: payload,
    paramsSerializer: { indexes: null },
    timeout: 30000,
    donNotShowLoading: true
  })
}

// @Tags TgBot
// @Summary 查询 Bot 文件管理设置与运行状态
// @Security ApiKeyAuth
// @Router /tgBot/getTgFileConfig [get]
export const getTgFileConfig = (params) => fileRequest('get', 'getTgFileConfig', params)

// @Tags TgBot
// @Summary 保存 Bot 文件管理设置并更新接收状态
// @Security ApiKeyAuth
// @Router /tgBot/updateTgFileConfig [put]
export const updateTgFileConfig = (data) => fileRequest('put', 'updateTgFileConfig', data)

// @Tags TgBot
// @Summary 读取本人的 Bot 上传加入码
// @Security ApiKeyAuth
// @Router /tgBot/getTgUploadInvite [get]
export const getTgUploadInvite = (params) => fileRequest('get', 'getTgUploadInvite', params)

// @Tags TgBot
// @Summary 更换本人的 Bot 上传加入码
// @Security ApiKeyAuth
// @Router /tgBot/resetTgUploadInvite [post]
export const resetTgUploadInvite = (data) => fileRequest('post', 'resetTgUploadInvite', data)

// @Tags TgBot
// @Summary 移除指定 Bot 的上传管理员
// @Security ApiKeyAuth
// @Router /tgBot/removeTgUploadAdmin [delete]
export const removeTgUploadAdmin = (params) => fileRequest('delete', 'removeTgUploadAdmin', params)

// @Tags TgBot
// @Summary 查询当前 Bot 的待审上传申请
// @Security ApiKeyAuth
// @Router /tgBot/getTgUploadApplicationList [get]
export const getTgUploadApplicationList = (params) => fileRequest('get', 'getTgUploadApplicationList', params)

// @Tags TgBot
// @Summary 允许或拒绝上传申请
// @Security ApiKeyAuth
// @Router /tgBot/reviewTgUploadApplication [put]
export const reviewTgUploadApplication = (data) => fileRequest('put', 'reviewTgUploadApplication', data)

// @Tags TgBot
// @Summary 分页查询本人的文件仓库
// @Security ApiKeyAuth
// @Router /tgBot/getTgWarehouseList [get]
export const getTgWarehouseList = (params) => fileRequest('get', 'getTgWarehouseList', params)

// @Tags TgBot
// @Summary 核验并绑定 Bot 私密群组
// @Security ApiKeyAuth
// @Router /tgBot/createTgWarehouse [post]
export const createTgWarehouse = (data) => fileRequest('post', 'createTgWarehouse', data)

// @Tags TgBot
// @Summary 更新文件仓库名称或启用状态
// @Security ApiKeyAuth
// @Router /tgBot/updateTgWarehouse [put]
export const updateTgWarehouse = (data) => fileRequest('put', 'updateTgWarehouse', data)

// @Tags TgBot
// @Summary 重新核验文件仓库权限
// @Security ApiKeyAuth
// @Router /tgBot/verifyTgWarehouse [post]
export const verifyTgWarehouse = (data) => fileRequest('post', 'verifyTgWarehouse', data)

// @Tags TgBot
// @Summary 解绑空仓库，保留 Telegram 消息
// @Security ApiKeyAuth
// @Router /tgBot/deleteTgWarehouse [delete]
export const deleteTgWarehouse = (params) => fileRequest('delete', 'deleteTgWarehouse', params)

// @Tags TgBot
// @Summary 分页查询本人的资源合集
// @Security ApiKeyAuth
// @Router /tgBot/getTgResourceList [get]
export const getTgResourceList = (params) => fileRequest('get', 'getTgResourceList', params)

// @Tags TgBot
// @Summary 获取合集内容、顺序和分享链接
// @Security ApiKeyAuth
// @Router /tgBot/getTgResource [get]
export const getTgResource = (params) => fileRequest('get', 'getTgResource', params)

// @Tags TgBot
// @Summary 更新合集资料或按版本调整目录顺序
// @Security ApiKeyAuth
// @Router /tgBot/updateTgResource [put]
export const updateTgResource = (data) => fileRequest('put', 'updateTgResource', data)

// @Tags TgBot
// @Summary 删除本地合集与分享，保留 Telegram 原件
// @Security ApiKeyAuth
// @Router /tgBot/deleteTgResource [delete]
export const deleteTgResource = (params) => fileRequest('delete', 'deleteTgResource', params)

// @Tags TgBot
// @Summary 分页查询本人的分享链接
// @Security ApiKeyAuth
// @Router /tgBot/getTgShareList [get]
export const getTgShareList = (params) => fileRequest('get', 'getTgShareList', params)

// @Tags TgBot
// @Summary 创建合集分享链接
// @Security ApiKeyAuth
// @Router /tgBot/createTgShare [post]
export const createTgShare = (data) => fileRequest('post', 'createTgShare', data)

// @Tags TgBot
// @Summary 编辑合集分享规则
// @Security ApiKeyAuth
// @Router /tgBot/updateTgShare [put]
export const updateTgShare = (data) => fileRequest('put', 'updateTgShare', data)

// @Tags TgBot
// @Summary 重新生成分享码，旧链接失效
// @Security ApiKeyAuth
// @Router /tgBot/resetTgShare [post]
export const resetTgShare = (data) => fileRequest('post', 'resetTgShare', data)

// @Tags TgBot
// @Summary 移除指定分享链接
// @Security ApiKeyAuth
// @Router /tgBot/deleteTgShare [delete]
export const deleteTgShare = (params) => fileRequest('delete', 'deleteTgShare', params)

// @Tags TgBot
// @Summary 按用户和分享链接分页查询最新领取进度
// @Security ApiKeyAuth
// @Router /tgBot/getTgDeliveryList [get]
export const getTgDeliveryList = (params) => fileRequest('get', 'getTgDeliveryList', params)

// @Tags TgBot
// @Summary 删除已结束的领取记录，保留领取凭据与统计
// @Security ApiKeyAuth
// @Router /tgBot/deleteTgDelivery [delete]
export const deleteTgDelivery = (params) => fileRequest('delete', 'deleteTgDelivery', params)
