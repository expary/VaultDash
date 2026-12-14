import { fileRequest } from './tg-file'

// @Tags TgBot
// @Summary 分页查询本人 Bot 的可发布合集
// @Security ApiKeyAuth
// @Router /tgBot/getTgPublishResourceList [get]
export const getTgPublishResourceList = (params) => fileRequest('get', 'getTgPublishResourceList', params)

// @Tags TgBot
// @Summary 分页查询本人 Bot 的资源分类
// @Security ApiKeyAuth
// @Router /tgBot/getTgPublishCategoryList [get]
export const getTgPublishCategoryList = (params) => fileRequest('get', 'getTgPublishCategoryList', params)

// @Tags TgBot
// @Summary 新增或编辑资源分类
// @Security ApiKeyAuth
// @Router /tgBot/saveTgPublishCategory [put]
export const saveTgPublishCategory = (data) => fileRequest('put', 'saveTgPublishCategory', data)

// @Tags TgBot
// @Summary 删除未被使用的资源分类
// @Security ApiKeyAuth
// @Router /tgBot/deleteTgPublishCategory [delete]
export const deleteTgPublishCategory = (params) => fileRequest('delete', 'deleteTgPublishCategory', params)

// @Tags TgBot
// @Summary 分页查询本人 Bot 的发布目标
// @Security ApiKeyAuth
// @Router /tgBot/getTgPublishTargetList [get]
export const getTgPublishTargetList = (params) => fileRequest('get', 'getTgPublishTargetList', params)

// @Tags TgBot
// @Summary 新增或编辑发布目标
// @Security ApiKeyAuth
// @Router /tgBot/saveTgPublishTarget [put]
export const saveTgPublishTarget = ({ id, botRecordId, chatId, enabled }) =>
  fileRequest('put', 'saveTgPublishTarget', { id, botRecordId, chatId, enabled })

// @Tags TgBot
// @Summary 删除未被使用的发布目标
// @Security ApiKeyAuth
// @Router /tgBot/deleteTgPublishTarget [delete]
export const deleteTgPublishTarget = (params) => fileRequest('delete', 'deleteTgPublishTarget', params)

// @Tags TgBot
// @Summary 分页查询本人 Bot 的发布模板
// @Security ApiKeyAuth
// @Router /tgBot/getTgPublishTemplateList [get]
export const getTgPublishTemplateList = (params) => fileRequest('get', 'getTgPublishTemplateList', params)

// @Tags TgBot
// @Summary 新增或编辑发布模板
// @Security ApiKeyAuth
// @Router /tgBot/saveTgPublishTemplate [put]
export const saveTgPublishTemplate = (data) => fileRequest('put', 'saveTgPublishTemplate', data)

// @Tags TgBot
// @Summary 删除未被使用的发布模板
// @Security ApiKeyAuth
// @Router /tgBot/deleteTgPublishTemplate [delete]
export const deleteTgPublishTemplate = (params) => fileRequest('delete', 'deleteTgPublishTemplate', params)

// @Tags TgBot
// @Summary 分页查询本人 Bot 的分发规则
// @Security ApiKeyAuth
// @Router /tgBot/getTgPublishRuleList [get]
export const getTgPublishRuleList = (params) => fileRequest('get', 'getTgPublishRuleList', params)

// @Tags TgBot
// @Summary 新增或编辑分发规则
// @Security ApiKeyAuth
// @Router /tgBot/saveTgPublishRule [put]
export const saveTgPublishRule = ({ id, botRecordId, targetId, templateId, categoryIds, allCategories, enabled, automatic, schedule }) =>
  fileRequest('put', 'saveTgPublishRule', { id, botRecordId, targetId, templateId, categoryIds, allCategories, enabled, automatic, schedule })

// @Tags TgBot
// @Summary 删除未被使用的分发规则
// @Security ApiKeyAuth
// @Router /tgBot/deleteTgPublishRule [delete]
export const deleteTgPublishRule = (params) => fileRequest('delete', 'deleteTgPublishRule', params)

// @Tags TgBot
// @Summary 分页查询本人 Bot 的发布队列和记录
// @Security ApiKeyAuth
// @Router /tgBot/getTgPublishTaskList [get]
export const getTgPublishTaskList = (params) => fileRequest('get', 'getTgPublishTaskList', params)

// @Tags TgBot
// @Summary 预览合集分类、媒体和各发布目标
// @Security ApiKeyAuth
// @Router /tgBot/previewTgPublish [post]
export const previewTgPublish = (data) => fileRequest('post', 'previewTgPublish', data)

// @Tags TgBot
// @Summary 保存合集的发布编排
// @Security ApiKeyAuth
// @Router /tgBot/saveTgPublishSelection [put]
export const saveTgPublishSelection = (data) => fileRequest('put', 'saveTgPublishSelection', data)

// @Tags TgBot
// @Summary 按预览确认指定目标和发布时间
// @Security ApiKeyAuth
// @Router /tgBot/submitTgPublish [post]
export const submitTgPublish = (data) => fileRequest('post', 'submitTgPublish', data)

// @Tags TgBot
// @Summary 取消、重试发布任务或核对未确认的发送结果
// @Security ApiKeyAuth
// @Router /tgBot/updateTgPublishTask [put]
export const updateTgPublishTask = (data) => fileRequest('put', 'updateTgPublishTask', data)

// @Tags TgBot
// @Summary 获取本人合集预览图的 JPEG 缩略图
// @Security ApiKeyAuth
// @Router /tgBot/getTgPublishThumbnail [get]
export const getTgPublishThumbnail = (params) => fileRequest('get', 'getTgPublishThumbnail', params)
