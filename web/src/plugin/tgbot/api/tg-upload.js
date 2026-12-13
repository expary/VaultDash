import service from '@/utils/request'

const uploadRequest = (method,action,payload) => service({url:'/tgBot/'+action,method,[method==='get'||method==='delete'?'params':'data']:payload,timeout:30000,donNotShowLoading:true})

// @Tags TgBot
// @Summary 创建原文件批量上传任务
// @Security ApiKeyAuth
// @Router /tgBot/createTgUploadTask [post]
export const createTgUploadTask = (payload)=>uploadRequest('post','createTgUploadTask',payload)

// @Tags TgBot
// @Summary 按文件序号和字节偏移接收二进制分片
// @Security ApiKeyAuth
// @Router /tgBot/uploadTgFileChunk [post]
export const uploadTgFileChunk = (params,data,signal)=>service({url:'/tgBot/uploadTgFileChunk',method:'post',params,data,signal,headers:{'Content-Type':'application/octet-stream'},timeout:300000,donNotShowLoading:true})

// @Tags TgBot
// @Summary 完成传输并排队入库
// @Security ApiKeyAuth
// @Router /tgBot/completeTgUploadTask [post]
export const completeTgUploadTask = (payload)=>uploadRequest('post','completeTgUploadTask',payload)

// @Tags TgBot
// @Summary 重试上传任务，回执不明时需确认
// @Security ApiKeyAuth
// @Router /tgBot/retryTgUploadTask [post]
export const retryTgUploadTask = (payload)=>uploadRequest('post','retryTgUploadTask',payload)

// @Tags TgBot
// @Summary 取消上传并删除任务临时文件
// @Security ApiKeyAuth
// @Router /tgBot/cancelTgUploadTask [post]
export const cancelTgUploadTask = (payload)=>uploadRequest('post','cancelTgUploadTask',payload)

// @Tags TgBot
// @Summary 查询上传任务及文件进度
// @Security ApiKeyAuth
// @Router /tgBot/getTgUploadTask [get]
export const getTgUploadTask = (payload)=>uploadRequest('get','getTgUploadTask',payload)

// @Tags TgBot
// @Summary 分页查询上传任务
// @Security ApiKeyAuth
// @Router /tgBot/getTgUploadTaskList [get]
export const getTgUploadTaskList = (payload)=>uploadRequest('get','getTgUploadTaskList',payload)

// @Tags TgBot
// @Summary 分页查询上传接口及授权范围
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
// @Summary 检查本地 Telegram 服务及 Bot API 模式
// @Security ApiKeyAuth
// @Router /tgBot/getTgBotEndpoint [get]
export const getTgBotEndpoint = (payload)=>uploadRequest('get','getTgBotEndpoint',payload)

// @Tags TgBot
// @Summary 确认退出原服务并切换 Bot API 模式
// @Security ApiKeyAuth
// @Router /tgBot/switchTgBotEndpoint [put]
export const switchTgBotEndpoint = (payload)=>uploadRequest('put','switchTgBotEndpoint',payload)
