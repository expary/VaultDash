import { ElMessage, ElMessageBox } from 'element-plus'
import { formatDate } from '@/utils/format'

export const FILE_KINDS = {
  document: '文档', video: '视频', photo: '图片', audio: '音频',
  voice: '语音', animation: '动画', video_note: '视频留言', text: '文字'
}
export const SEND_MODES = { all: '全部发送', page: '分页发送', catalog: '按目录领取' }
export const RESOURCE_STATUS = { draft: '收录中', ready: '已保存', paused: '已暂停' }
export const DELIVERY_STATUS = { queued: '等待发送', sending: '发送中', partial: '部分成功', success: '全部成功', failed: '发送失败' }
export const ENABLED_STATUS = { enabled: '已启用', disabled: '已停用' }

export function fileSize(bytes) {
  if (bytes == null) return '—'
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  let unit = 0
  while (bytes >= 1024 && unit < units.length - 1) {
    bytes /= 1024
    unit++
  }
  return bytes.toLocaleString('zh-CN', { maximumFractionDigits: 2 }) + ' ' + units[unit]
}

export const fileDate = (value) => value && !value.startsWith('0001-') ? formatDate(value) : '—'
export const botLabel = (bot) => bot.username ? '@' + bot.username : bot.telegramName || bot.name

// 下拉列表只保留需要的字段，避免长期持有分页响应里的头像。
export async function fileOptions(api, params, select) {
  const result = []
  for (let page = 1; ; page++) {
    const res = await api({ ...params, page, pageSize: 100 })
    if (res.code !== 0) throw new Error('选项加载失败')
    const rows = res.data.list || []
    result.push(...rows.map(select))
    if (!rows.length || result.length >= res.data.total) return result
  }
}

export function confirmFileAction(title, text, confirmButtonText = title) {
  return ElMessageBox.confirm(text, title, {
    type: 'warning', confirmButtonText, cancelButtonText: '取消',
    confirmButtonClass: /删除|解绑|移除/.test(title) ? 'el-button--danger' : ''
  }).catch(() => false)
}

export async function copyFileText(text, label = '链接') {
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success(label + '已复制')
  } catch {
    await ElMessageBox.prompt('当前浏览器不支持自动复制，请选中并复制下方内容。', '复制' + label, {
      inputValue: text, confirmButtonText: '关闭', showCancelButton: false
    }).catch(() => {})
  }
}

export function shareState(share) {
  if (!share.enabled) return { label: '已暂停', type: 'info' }
  if (share.expiresAt && Date.parse(share.expiresAt) <= Date.now()) return { label: '已过期', type: 'warning' }
  if (share.maxClaims && share.claims >= share.maxClaims) return { label: '已领完', type: 'warning' }
  return { label: '已启用', type: 'success' }
}

export function shareInput(share) {
  const { ID, resourceId, mode, protect, requiredChatId, maxClaims, expiresAt, enabled } = share
  return { id: ID, resourceId, mode, protect, requiredChatId, maxClaims, expiresAt, enabled }
}
