// 浏览器检查只使用合成数据，禁止请求真实 Bot、密钥和用户资料。
export const useBtnAuth = () => ({ warehouses: true, resources: true, shares: true, deliveries: true, interfaces: true })
export const formatDate = value => value.slice(0, 19).replace('T', ' ')
const now = new Date().toISOString()
const titles = ['冬季旅行摄影入门与实拍课程合集', '海报', '多语言🧑🏽‍💻课程'.repeat(15), '课程讲义.pdf', '设计素材', '配乐', '活动方案', '演示动画', '课程录屏', '说明']
const kinds = [['document', 'video'], ['photo'], ['video'], ['document'], ['photo'], ['audio'], ['text'], ['animation'], ['video_note'], ['voice']]
const bots = ['云端资料助手', '图册管理', '示例'.repeat(30), '课程 Bot'].map((name, i) => ({
  ID: i + 1, name, telegramName: name, botId: String(123456789 + i), occupied: !i,
  status: ['available', 'available', 'invalid', 'unknown'][i], username: ['library_bot', 'album_bot', 'a_very_long_name_just_for_tests_bot', 'course_bot'][i],
  CreatedAt: now, UpdatedAt: now, profileSyncedAt: now, descriptionsCurrent: true, checkedAt: now
}))
const warehouses = ['课程资料库', '摄影', '特别长的仓库名称'.repeat(12)].map((name, i) => ({
  ID: i + 1, name, botRecordId: i + 1, enabled: i !== 2, chatId: '-12345678', group: { title: '资料群' },
  receiverStatus: ['running', 'error', 'stopped'][i], pendingApplications: i === 1 ? 2 : 0,
  resourceCount: i * 11, fileCount: 28, totalSize: 1234567, createdAt: now, verifiedAt: now
}))
const items = titles.map((title, i) => ({
  ID: 26 - i, resourceId: 100 + i, resourceTitle: title, title, kinds: kinds[i], enabled: i !== 3,
  botRecordId: 1, warehouseName: warehouses[0].name, warehouseId: 1, createdAt: now, updatedAt: now,
  recipientCount: i, claims: i * 2, maxClaims: 0, status: i === 4 ? 'paused' : 'ready', mode: 'all',
  code: 'example-' + i, url: 'https://example.invalid/' + i, shareCode: 'example-' + i, userId: String(1050000000 + i),
  sentFiles: i, totalFiles: i + 1, fileCount: i + 1, sentCount: i, totalCount: i + 1, lastError: i === 2 ? '网络异常'.repeat(30) : ''
}))
const files = ['课程导读.pdf', '相机设置与曝光.mp4', '构图练习.pdf', '日出时的光线.jpg', '山间云雾.jpg', '沿途风景.jpg', '高光与阴影的后期处理及常见问题'.repeat(4) + '.mp4', '调色预设.zip', '实拍演示.mp4', '拍摄清单.pdf', '课后练习.pdf'].map((fileName, i) => ({
  ID: i + 1, fileName, fileSize: (i + 3) * 512345, mediaGroupId: i >= 3 && i < 6 ? 'album' : '',
  caption: i === 6 ? '拍摄说明'.repeat(70) : '', kind: fileName.endsWith('.jpg') ? 'photo' : fileName.endsWith('.mp4') ? 'video' : 'document'
}))
const keys = ['课程归档接口', '摄影归档'].map((name, i) => ({
  ID: i + 1, name, warehouseId: 1, botRecordId: 1, warehouseName: warehouses[i].name, allowedIps: ['127.0.0.1/32'],
  lastUsedAt: i ? now : null, createdAt: now, success: !i, keyId: i + 1, action: i ? 'completeTgUploadTask' : 'createTgUploadTask', address: '127.0.0.1'
}))
const lists = {
  getTgBotList: bots, getTgWarehouseList: warehouses, getTgResourceList: items, getTgShareList: items,
  getTgDeliveryList: items.map((r, i) => ({ ...r, status: i === 2 ? 'failed' : i === 3 ? 'partial' : 'success' })),
  getTgUploadKeyList: keys, getTgUploadCallList: keys, getTgUploadApplicationList: [{ ID: 99, name: "用户示例", username: "demo", userId: "1234567890", createdAt: now }]
}
export default async function request({ url, params, data }) {
  const method = url.split('/').pop()
  const groups = warehouses.map(w => ({ title: w.name, chatId: '-' + w.ID, memberCount: 23, type: 'supergroup', role: 'administrator', visibility: 'private', verifiedAt: now }))
  if (method === 'getTgBotGroupList') return { code: 0, data: groups }
  if (method === 'syncTgBotGroups') return { code: 0, data: { groups, verified: 3, discovery: 'ready' } }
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
  const list = params?.keyword === '无结果' || (window.emptyInterfaces && lists[method] === keys) ? [] : lists[method]
  return { code: 0, data: { list, page: 1, pageSize: 10, total: list === items && params?.pageSize === 10 ? 23 : list.length } }
}
