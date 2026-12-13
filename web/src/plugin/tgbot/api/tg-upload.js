import service from '@/utils/request'

const uploadRequest = (method,action,payload) => service({url:'/tgBot/'+action,method,[method==='get'||method==='delete'?'params':'data']:payload,timeout:30000,donNotShowLoading:true})

// @Tags TgBot
// @Summary 分页查询上传接口及授权范围，默认仅可用密钥
// @Security ApiKeyAuth
// @Router /tgBot/getTgUploadKeyList [get]
export const getTgUploadKeyList = (payload)=>uploadRequest('get','getTgUploadKeyList',payload)

// @Tags TgBot
// @Summary 分页查询上传接口调用记录
// @Security ApiKeyAuth
// @Router /tgBot/getTgUploadCallList [get]
export const getTgUploadCallList = (payload)=>uploadRequest('get','getTgUploadCallList',payload)

// @Tags TgBot
// @Summary 登记仓库上传密钥摘要及 IP 白名单
// @Security ApiKeyAuth
// @Router /tgBot/createTgUploadKey [post]
export const createTgUploadKey = (payload)=>uploadRequest('post','createTgUploadKey',payload)

// @Tags TgBot
// @Summary 撤销上传密钥
// @Security ApiKeyAuth
// @Router /tgBot/revokeTgUploadKey [delete]
export const revokeTgUploadKey = (payload)=>uploadRequest('delete','revokeTgUploadKey',payload)

// @Tags TgBot
// @Summary 检查本地 Telegram Bot API 服务
// @Security ApiKeyAuth
// @Router /tgBot/getTgBotEndpoint [get]
export const getTgBotEndpoint = ()=>uploadRequest('get','getTgBotEndpoint')
