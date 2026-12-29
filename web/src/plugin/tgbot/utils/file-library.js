import { ElMessage, ElMessageBox } from 'element-plus'
import { formatDate } from '@/utils/format'

export const FILE_KINDS = {
  document: '文档', video: '视频', photo: '图片', audio: '音频',
  voice: '语音', animation: '动画', video_note: '视频留言', text: '文字'
}
export const SEND_MODES = { all: '全部发送', page: '分页发送', catalog: '按目录领取' }
export const RESOURCE_STATUS = { draft: '收录中', deleting: '待清理', ready: '已保存', paused: '已暂停' }
export const DELIVERY_STATUS = { queued: '等待发送', sending: '发送中', partial: '部分成功', success: '全部成功', failed: '发送失败' }
export const ENABLED_STATUS = { enabled: '已启用', disabled: '已停用' }
export const RECEIVER_STATUS = { stopped: '未启动', starting: '启动中', running: '正在接收', error: '运行异常', conflict: '服务冲突' }
export const receiverTag = (status) => ({ running: 'success', error: 'danger', conflict: 'danger', starting: 'warning' })[status] || 'info'

export function uploaderName(resource) {
  if (resource.uploaderName) return resource.uploaderName
  if (resource.uploaderUsername) return '@' + resource.uploaderUsername
  return resource.uploaderId ? 'ID ' + resource.uploaderId : '未知'
}

export function uploaderInfo(resource) {
  const { uploaderName: name, uploaderUsername: username, uploaderId: id } = resource
  return [name, username && '@' + username, id && 'ID ' + id].filter(Boolean).join(' · ') || '未知'
}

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
export const botLabel = (bot) => bot.username ? '@' + bot.username : bot.telegramName || bot.name || bot.label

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
    type: 'warning', customClass: 'mg-message', confirmButtonText, cancelButtonText: '取消',
    confirmButtonClass: /删除|解绑|移除/.test(title) ? 'el-button--danger' : ''
  }).catch(() => false)
}

export async function copyFileText(text, label = '链接') {
  if (!text) return
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
    } else {
      // HTTP 后台可能没有异步剪贴板权限，在当前弹窗内保留用户点击触发的复制操作。
      const active = document.activeElement
      const input = document.createElement('textarea')
      input.value = text
      input.readOnly = true
      input.style.cssText = 'position:fixed;left:-9999px;top:0;opacity:0'
      const container = active?.closest('[role="dialog"]') || document.body
      container.appendChild(input)
      try {
        input.select()
        if (!document.execCommand('copy')) throw new Error('copy unavailable')
      } finally {
        input.remove()
        active?.focus({ preventScroll: true })
      }
    }
    ElMessage.success(label + '已复制')
  } catch {
    await ElMessageBox.prompt('当前浏览器不支持自动复制，请选中并复制下方内容。', '复制' + label, {
      customClass: 'mg-message', inputValue: text, confirmButtonText: '关闭', showCancelButton: false
    }).catch(() => {})
  }
}

export function copyAppendCommand(code) {
  if (!code) {
    ElMessage.warning('此合集暂无分享链接，请先创建分享')
    return
  }
  return copyFileText('/append ' + code, '追加命令')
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

export const kindNames = (kinds) => kinds?.map(kind => FILE_KINDS[kind] || kind).join('、') || '暂无内容'
export const resourceName = (row) => row.resourceTitle || '资源 #' + row.resourceId
export const shortDate = (value) => fileDate(value).slice(5, 16) || '—'
