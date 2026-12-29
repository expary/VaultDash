// 全部为合成数据。浏览器测试禁止访问真实 Bot 或后端。
const now = '2026-12-23T01:10:00Z'
const bots = [{ ID: 1, name: '摄影助手', status: 'available', receiver: 'running' }, { ID: 2, name: '第二个 Bot', status: 'unchecked', receiver: 'stopped' }]
const trend = Array.from({ length: 30 }, (_, i) => ({ date: new Date(Date.parse(now) - (29 - i) * 86400000).toISOString().slice(0, 10), resources: i % 7, published: i % 4, claims: (i * 9) % 11 }))
const posts = Array.from({ length: 13 }, (_, i) => ({ postId: 22 - i, postedAt: now, syncedAt: i < 2 ? now : null, title: i === 0 ? '旅行摄影入门'.repeat(25) : '', views: [0, 340][i] ?? null, comments: null, reactions: !i ? 3 : null, forwards: i === 1 ? 0 : null }))
const channels = [
  { chatId: '-1001234567890', botRecordIds: [1], title: '旅行摄影频道', username: 'photo_channel', type: 'channel', memberCount: 12345, countAt: now, countCurrent: true, posts },
  { chatId: '-1001234567891', botRecordIds: [1, 2], title: '摄影教程与素材'.repeat(25), username: '', type: 'channel', memberCount: null, countAt: null, countCurrent: false, posts: [{ ...posts[0], views: null, syncedAt: null }] },
  { chatId: '-1001234567892', botRecordIds: [1], title: '摄影交流群公告', type: 'channel', memberCount: 0, countAt: now, countCurrent: false, posts: [] }
]
window.dashboardCalls = []
let receivedMetrics = false
export const formatDate = (value) => value
export default async function service({ url, data, params }) {
  window.dashboardCalls.push({ url, data, params })
  if (url === '/tgBot/syncTgDashboardChannel') {
    if (window.holdSync) await new Promise((resolve) => { window.releaseSync = resolve })
    if (window.cachedSync && data.chatId === channels[0].chatId) {
      return { code: 0, data: { status: 'cached', countCurrent: false, requested: 0, updated: 0 } }
    }
    if (window.sharedSync && data.chatId === channels[1].chatId) {
      const status = window.sharedSync[data.botRecordId - 1]
      if (status === 'error') throw new Error('同步请求失败')
      if (status === 'ok') channels[1].posts[0] = { ...posts[0], views: 9 }
      return { code: 0, data: { status, countCurrent: status !== 'unavailable', requested: status === 'cached' ? 0 : 1, updated: status === 'ok' ? 1 : 0 } }
    }
    if (window.failSync) return { code: 0, data: { status: 'unavailable', countCurrent: false, requested: 2, updated: 0 } }
    if (window.firstSync && data.chatId === channels[0].chatId && data.botRecordId === 1) {
      receivedMetrics = true
      return { code: 0, data: { status: 'ok', countCurrent: true, requested: 2, updated: 2 } }
    }
    return { code: 0, data: { status: 'partial', countCurrent: true, requested: 2, updated: 1 } }
  }
  if (url !== '/tgBot/getTgDashboard') throw new Error('非看板请求')
  if (window.failRead) return { code: 7 }
  const empty = params.botRecordId === 2
  let visible = empty ? [] : channels
  if (window.firstSync) {
    const known = posts.slice(0, 2)
    visible = [{ ...channels[0], posts: receivedMetrics ? known : known.map((p) => ({
      ...p, views: null, reactions: null, forwards: null, syncedAt: null
    })) }]
  }
  return { code: 0, data: { bots, asOf: now, trend, channels: visible, resources: 38, files: 123, groups: 4, warehouses: 2, bytes: 1980000000, shares: 16, activeShares: 12, published: 32, queue: 3, attention: 2, claims: empty ? 0 : 75, recipients: 21 } }
}
