// Parse Telegram links locally so the message ID and URL never leave the browser.
export function groupReference(value) {
  const text = value.trim()
  if (/^(?:-[1-9][0-9]{0,15}|@[A-Za-z0-9_]{1,32})$/.test(text)) return text
  const match = text.match(
    /^(?:https?:\/\/)?(?:t\.me|telegram\.me)\/([^?#\s]+)(?:[?#][^\s]*)?$/i
  )
  if (!match) return ''
  const path = match[1].replace(/\/$/, '')
  const privatePost = path.match(/^c\/([1-9][0-9]{0,11})\/(?:[0-9]+\/)?[0-9]+$/)
  if (privatePost && Number(privatePost[1]) <= 997852516352) {
    return String(-1000000000000 - Number(privatePost[1]))
  }
  const publicPost = path.match(
    /^([A-Za-z][A-Za-z0-9_]{0,31})(?:\/[0-9]+){0,2}$/
  )
  if (
    !publicPost ||
    /^(c|joinchat|addlist|share|contact|proxy|s)$/i.test(publicPost[1])
  )
    return ''
  return '@' + publicPost[1]
}

// 普通群和未收到消息回执的任务没有可定位的原帖。
export function groupPostLink(chatId, messageId) {
  const channel = -Number(chatId) - 1000000000000
  if (!Number.isSafeInteger(channel) || channel < 1 || channel > 997852516352) return ''
  if (!Number.isSafeInteger(messageId) || messageId < 1) return ''
  return 'https://t.me/c/' + channel + '/' + messageId
}
