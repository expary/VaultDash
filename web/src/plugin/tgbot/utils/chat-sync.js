import { onScopeDispose } from 'vue'
import { emitter } from '@/utils/bus'

// 只通知哪个 Bot 的群聊变了，各页面按自己的权限重新读取，不在标签页间传递资料。
const event = 'tgbot:chats-updated'
const channel = typeof BroadcastChannel === 'function' ? new BroadcastChannel(event) : null
channel?.addEventListener('message', ({ data }) => {
  if (Number.isSafeInteger(data) && data > 0) emitter.emit(event, data)
})

export function notifyChatSync(botRecordId) {
  emitter.emit(event, botRecordId)
  channel?.postMessage(botRecordId)
}

export function onChatSync(refresh) {
  emitter.on(event, refresh)
  onScopeDispose(() => emitter.off(event, refresh))
}
