import { h, shallowRef, watch } from 'vue'
import ChatLabel from '../components/chat-label.vue'

// 详情跟随列表刷新，队列行移出当前页时仍能查看已打开的记录。
export function useDetailRow(list) {
  const opened = shallowRef()
  watch(() => list.value?.rows, rows => {
    if (opened.value) opened.value = rows?.find(row => row.ID === opened.value.ID) || opened.value
  })
  return opened
}

export function publishChat(row) {
  return row.group || {
    title: row.targetTitle || row.title || row.chatId,
    type: row.type || (row.discussionId ? 'channel' : 'group'),
    avatarStatus: 'unknown'
  }
}

// 原生文本节点可安全显示 Telegram 名称，确认时用 ID 区分同名目标。
export function chatMessage(text, rows) {
  return h('div', [text, h('div', { class: 'grid gap-2 mt-2 overflow-auto', style: { maxHeight: '40vh' } }, rows.map(row => {
    const group = publishChat(row)
    return h(ChatLabel, { group, label: group.title + '（' + row.chatId + '）', wrap: true })
  }))])
}
