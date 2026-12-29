// 浏览器检查只使用合成数据，禁止请求真实 Bot、密钥和用户资料。
export const useBtnAuth = () => ({ warehouses: true, resources: true, shares: true, deliveries: true, interfaces: true,
  pending: true, targets: true, categories: true, rules: true, templates: true, queue: true, history: true })
export const formatDate = value => value.slice(0, 19).replace('T', ' ')
const now = new Date().toISOString()
const titles = ['冬季旅行摄影入门与实拍课程合集', '海报', '多语言🧑🏽‍💻课程'.repeat(15), '课程讲义.pdf', '设计素材', '配乐', '活动方案', '演示动画', '课程录屏', '说明']
const kinds = [['document', 'video'], ['photo'], ['video'], ['document'], ['photo'], ['audio'], ['text'], ['animation'], ['video_note'], ['voice']]
const bots = ['云端资料助手', '图册管理', '示例'.repeat(30), '课程 Bot'].map((name, i) => ({
  ID: i + 1, name, telegramName: name, botId: String(123456789 + i), occupied: !i,
  status: ['available', 'available', 'invalid', 'unknown'][i], username: ['library_bot', 'album_bot', 'a_very_long_name_just_for_tests_bot', 'course_bot'][i],
  CreatedAt: now, UpdatedAt: now, profileSyncedAt: now, descriptionsCurrent: true, checkedAt: now
}))
const channel = { chatId: '-1001234567890', type: 'channel', title: '旅行摄影频道', avatar: previewPhoto(1), avatarStatus: 'ready' }
const discussion = { chatId: '-1009876543210', type: 'supergroup', title: '旅行摄影讨论组', avatar: previewPhoto(2), avatarStatus: 'ready' }
const plainGroup = { chatId: '-987654321', type: 'group', title: '旅行摄影交流群', avatarStatus: 'none' }
const warehouses = ['课程资料库', '摄影', '特别长的仓库名称'.repeat(12)].map((name, i) => ({
  ID: i + 1, name, botRecordId: i + 1, enabled: i !== 2, chatId: '-' + (i + 1), group: { ...discussion, chatId: '-' + (i + 1), title: i === 2 ? name : '资料群' },
  receiverStatus: ['running', 'error', 'stopped'][i], pendingApplications: i === 1 ? 2 : 0,
  resourceCount: i * 11, fileCount: 28, totalSize: 1234567, createdAt: now, verifiedAt: now
}))
const items = titles.map((title, i) => ({
  ID: 26 - i, resourceId: 100 + i, resourceTitle: title, title, kinds: kinds[i], enabled: i !== 3,
  botRecordId: 1, warehouseName: warehouses[0].name, warehouseId: 1, createdAt: now, updatedAt: now,
  requiredChatId: i ? '' : channel.chatId, requiredGroup: i ? null : channel,
  recipientCount: i, claims: i * 2, maxClaims: 0, status: i === 4 ? 'paused' : 'ready', mode: 'all',
  code: 'example-' + i, url: 'https://example.invalid/' + i, shareCode: 'example-' + i, userId: String(1050000000 + i),
  sentFiles: i, totalFiles: i + 1, fileCount: i + 1, sentCount: i, totalCount: i + 1, lastError: i === 2 ? '网络异常'.repeat(30) : ''
}))
const files = ['课程导读.pdf', '相机设置与曝光.mp4', '构图练习.pdf', '日出时的光线.jpg', '山间云雾.jpg', '沿途风景.jpg', '高光与阴影的后期处理及常见问题'.repeat(4) + '.mp4', '调色预设.zip', '实拍演示.mp4', '拍摄清单.pdf', '课后练习.pdf'].map((fileName, i) => ({
  ID: i + 1, fileName, fileSize: (i + 3) * 512345, mediaGroupId: i >= 3 && i < 6 ? 'album' : '',
  caption: i === 6 ? '拍摄说明'.repeat(70) : '', kind: fileName.endsWith('.jpg') ? 'photo' : fileName.endsWith('.mp4') ? 'video' : 'document'
}))
const keys = ['课程归档接口', '摄影归档'].map((name, i) => ({
  ID: i + 1, name, warehouseId: i + 1, botRecordId: i + 1, warehouseName: warehouses[i].name, group: warehouses[i].group, allowedIps: ['127.0.0.1/32'],
  lastUsedAt: i ? now : null, createdAt: now, success: !i, keyId: i + 1, action: i ? 'completeTgUploadTask' : 'createTgUploadTask', address: '127.0.0.1'
}))
const publishTarget = { ID: 10, botRecordId: 1, group: channel, discussion, title: channel.title, chatId: channel.chatId, type: channel.type, discussionId: discussion.chatId, discussionTitle: discussion.title, enabled: true, updatedAt: now }
const publishTemplate = { ID: 6, botRecordId: 1, name: '摄影专题', body: '{标题}\n{描述}', mode: 'video', photoCount: 3, videoLimit: 0, intervalSeconds: 3, protect: true, updatedAt: now }
const publishCategory = { ID: 1, botRecordId: 1, name: '摄影', createdAt: now, updatedAt: now }
const publishRule = { ID: 11, botRecordId: 1, targetId: 10, targetTitle: channel.title, group: channel, chatId: channel.chatId, type: channel.type, templateId: 6, templateName: publishTemplate.name, categories: ['摄影'], categoryIds: [1], enabled: true, automatic: true, schedule: [{ time: '09:00', count: 2 }, { time: '17:30', count: 3 }], updatedAt: now }
const publishTask = { ...publishRule, resourceId: 26, title: titles[0], discussion, discussionId: discussion.chatId, mode: 'video', photoIds: [1, 2], videoIds: [3], sentVideos: 0, caption: titles[0], scheduledAt: now, status: 'failed', lastError: '目标已停用' }
const lists = {
  getTgPublishResourceList: items.map((item, i) => ({ ...item, categories: i % 2 ? [] : ['摄影', '旅行'], taskCount: i % 3 })),
  getTgPublishCategoryList: [publishCategory], getTgPublishTargetList: [publishTarget], getTgPublishTemplateList: [publishTemplate],
  getTgPublishRuleList: [publishRule, { ...publishRule, ID: 12, targetId: 20, group: plainGroup, chatId: plainGroup.chatId, type: plainGroup.type, targetTitle: plainGroup.title, automatic: true, schedule: null }], getTgPublishTaskList: [
    { ...publishTask, version: 2 },
    { ...publishTask, ID: 12, version: 4, status: 'uncertain', lastError: '请核对主帖' },
    { ...publishTask, ID: 13, version: 7, status: 'uncertain', postId: 521, replyId: 707, videoIds: [3, 4], sentVideos: 1, lastError: '请核对视频' },
    { ...publishTask, ID: 14, version: 1, status: 'queued', automatic: true, scheduledAt: '2099-01-01T01:00:00Z', lastError: '' },
    { ...publishTask, ID: 15, version: 3, status: 'uncertain', mode: 'media', postId: 521, replyId: 707, replyPhotoIds: [4, 5], sentPhotos: 1, videoIds: [], replyBatches: null, lastError: '请核对图片' },
    { ...publishTask, ID: 16, version: 5, status: 'uncertain', mode: 'media', postId: 521, replyId: 707, replyPhotoIds: [4, 5, 7], sentPhotos: 1, videoIds: [3, 6, 8], sentVideos: 1, replyBatches: [[3, 4], [5, 6, 7], [8]], lastError: '请核对相册' }
  ],
  getTgBotList: bots, getTgWarehouseList: warehouses, getTgResourceList: items, getTgShareList: items,
  getTgDeliveryList: items.map((r, i) => ({ ...r, waiting: i === 9, status: i === 7 ? 'queued' : i === 8 ? 'sending' : i === 3 || i === 9 ? 'partial' : i === 2 ? 'failed' : 'success' })),
  getTgUploadKeyList: keys, getTgUploadCallList: keys, getTgUploadApplicationList: [{ ID: 99, name: "用户示例", username: "demo", userId: "1234567890", createdAt: now }]
}
// 隔离测试用的两张 JPEG，供勾选、排序和目标预览共用。
function previewPhoto(id) {
  const canvas = document.createElement('canvas')
  canvas.width = 360
  canvas.height = 260
  const ctx = canvas.getContext('2d')
  const sky = ctx.createLinearGradient(0, 0, 0, 210)
  sky.addColorStop(0, id === 1 ? '#6ea2bc' : '#998eaf')
  sky.addColorStop(1, id === 1 ? '#f4ebd3' : '#f8c598')
  ctx.fillStyle = sky
  ctx.fillRect(0, 0, 360, 260)
  ctx.fillStyle = '#fff1cb'
  ctx.beginPath()
  ctx.arc(id === 1 ? 250 : 110, 86, 29, 0, Math.PI * 2)
  ctx.fill()
  const ridges = id === 1 ? ['#9bb8bd', '#638b99', '#376477', '#244351'] : ['#c09599', '#96778a', '#6b5875', '#433955']
  ridges.forEach((color, i) => {
    ctx.fillStyle = color
    ctx.beginPath()
    ctx.moveTo(0, 260)
    for (let x = 0; x <= 360; x++) {
      const y = 113 + i * 33 + 25 * Math.cos(x / 48 + i * 3 + id * 4) + 9 * Math.sin(x / 19 + i) + 2 * Math.sin(x / 3)
      ctx.lineTo(x, y)
    }
    ctx.lineTo(360, 260)
    ctx.fill()
  })
  return canvas.toDataURL('image/jpeg').split(',')[1]
}

// 已返回的列表仍需收到同步通知，才能读到 Bot 管理刚核验的新资料。
window.changeChannel = (title, clear = false) => {
  channel.title = publishTarget.title = publishRule.targetTitle = title
  channel.avatar = clear ? null : discussion.avatar
  channel.avatarStatus = clear ? 'none' : 'ready'
}
window.setQueuePost = postId => {
  lists.getTgPublishTaskList[0] = postId
    ? { ...publishTask, version: 3, status: 'waiting', postId, lastError: '' }
    : { ...publishTask, version: 2 }
}
const selections = new Map()
export default async function request({ url, params, data }) {
  const method = url.split('/').pop()
  const deleteLists = { deleteTgResource: 'getTgResourceList', deleteTgShare: 'getTgShareList', deleteTgDelivery: 'getTgDeliveryList' }
  if (deleteLists[method]) {
    window.batchDeleteCalls ||= []
    window.batchDeleteCalls.push({ method, ids: params.ids || [params.id] })
    if (window.failBatchDelete) return { code: 7, msg: '测试删除失败' }
    window.deletedFileRecords ||= {}
    const list = deleteLists[method]
    window.deletedFileRecords[list] = [...(window.deletedFileRecords[list] || []), ...(params.ids || [params.id])]
    return { code: 0 }
  }
  if (method === 'previewTgPublish') {
    const direct = data.resourceId !== 26
    const content = data.content || selections.get(data.resourceId) || {
      title: direct ? '海岛日记' : titles[0], description: '冬季旅行实拍', direct, caption: '',
      targetIds: data.resourceId === 24 ? [10, 12] : direct ? [] : [10], categoryIds: direct ? [] : [1],
      photoIds: direct ? [1, 2, 3] : [1, 2], replyPhotoIds: [], videoIds: direct ? [] : [3]
    }
    const media = ['photo', 'photo', direct ? 'photo' : 'video'].map((kind, i) => ({ ID: i + 1, position: i + 1, kind, name: ['海岸', '松林', direct ? '晚霞' : '摄影技巧.mp4'][i], fileSize: 1048576 }))
    if (data.resourceId === 23) {
      if (!data.content) Object.assign(content, { photoIds: [1], replyPhotoIds: [3], videoIds: [2, 4] })
      Object.assign(media[1], { kind: 'video', name: '松林.mp4' })
      media.push({ ID: 4, position: 4, kind: 'video', name: '星夜.mp4', fileSize: 1048576 })
    }
    const route = { ...publishTask, discussionTitle: publishTarget.discussionTitle, ...content, mode: content.direct ? 'media' : 'video', caption: content.caption || content.title + '\n' + content.description, blocked: content.photoIds.length ? '' : '请至少选择一张预览图' }
    if (data.resourceId === 23) {
      const replies = [...content.replyPhotoIds, ...content.videoIds]
      route.replyBatches = [[2, 3], [4]].map(batch => batch.filter(id => replies.includes(id))).filter(batch => batch.length)
    }
    if (content.direct && content.commentKeyword) Object.assign(route, { mode: 'comment', videoIds: [], replyPhotoIds: [], caption: route.caption + '\n在本帖下评论「' + content.commentKeyword + '」' })
    const routes = content.direct || content.categoryIds.length ? [route, { ...route, targetId: 12, group: discussion, targetTitle: discussion.title, chatId: discussion.chatId, discussion: null, discussionId: '', blocked: route.mode === 'comment' ? '评论私发仅支持已绑定讨论组的频道' : content.direct ? route.blocked : '目标或订阅已停用' }] : []
    content.targetIds = content.targetIds.filter(id => routes.some(r => r.targetId === id && !r.blocked))
    window.previewContent = structuredClone(content)
    return { code: 0, data: { content, categories: [publishCategory], routes, media, version: 'a'.repeat(64) } }
  }
  if (method === 'getTgPublishThumbnail') return { code: 0, data: previewPhoto(params.id) }
  if (/^(save|submit|update)TgPublish/.test(method)) {
    window.publishRequest = JSON.parse(JSON.stringify({ method, data }))
    if (method === 'saveTgPublishSelection') selections.set(data.resourceId, window.publishRequest.data.content)
    if (method === 'saveTgPublishRule') Object.assign(lists.getTgPublishRuleList.find(rule => rule.ID === data.id), window.publishRequest.data)
    return { code: 0 }
  }
  const groups = [plainGroup, channel, discussion, ...warehouses.map(w => w.group)].map(g => ({ ...g, memberCount: 23, role: 'administrator', visibility: 'private', verifiedAt: now }))
  if (method === 'getTgBotGroupList') return { code: 0, data: structuredClone(groups) }
  if (method === 'syncTgBotGroups') return { code: 0, data: { groups, verified: groups.length, discovery: 'ready' } }
  if (method === 'verifyTgBotGroup') return { code: 0, data: { groups, verified: 1 } }
  if (method === 'getTgUploadInvite') return { code: 0, data: { code: '000000' } }
  if (method === 'getTgFileConfig') return { code: 0, data: {
    ID: 1, enabled: true, status: 'running', commandStatus: 'ready', lastActiveAt: now, defaultWarehouseId: 1,
    adminIds: ['1000000001', '1000000002'], autoCollect: true, maxClaims: 0, expireHours: 0
  } }
  if (method === 'getTgBotEndpoint') return { code: 0, data: { localReady: true, localAddress: 'http://127.0.0.1:8081', maxFileSize: 2000 * 1048576 } }
  if (method === 'updateTgResource') {
    window.savedResource = data
    return { code: 0 }
  }
  if (method === 'getTgResource') {
    const draft = window.resourceDraft
    const resource = { ...items[0], description: '包含课程资料、拍摄样片和练习。', status: draft ? 'draft' : 'ready', kinds: ['document', 'video', 'photo'] }
    const saved = window.savedResource
    const draftItems = draft === 'empty' ? [] : [{ ID: 12, kind: 'text', text: '行程说明'.repeat(50) }, files[0]]
    if (!draft && saved) Object.assign(resource, { title: saved.title, description: saved.description })
    const contents = saved?.itemIds?.map(id => files.find(file => file.ID === id)) || [...files]
    return { code: 0, data: { resource, items: draft ? draftItems : contents, shares: draft ? [] : items.slice(0, 3) } }
  }
  if (!Object.hasOwn(lists, method)) throw new Error('未模拟接口 ' + method)
  window.fileQueries ||= {}
  window.fileQueries[method] = params
  let list = params?.keyword === '无结果' || (window.emptyInterfaces && lists[method] === keys) ? [] : lists[method]
  if (window.deletedFileRecords?.[method]) list = list.filter(row => !window.deletedFileRecords[method].includes(row.ID))
  return { code: 0, data: { list: structuredClone(list), page: 1, pageSize: 10, total: list === items && params?.pageSize === 10 ? 23 : list.length } }
}
