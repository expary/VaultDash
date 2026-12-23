// 旧任务未记录相册，沿用当时先图片后视频、每次一条的发送顺序。
export function replyBatches(row) {
  return row.replyBatches ?? [...(row.replyPhotoIds || []), ...(row.videoIds || [])].map(id => [id])
}

export function replyFormat(row) {
  const batches = replyBatches(row)
  const albums = batches.filter(batch => batch.length > 1).length
  const singles = batches.length - albums
  return [albums && albums + ' 组相册', singles && singles + ' 条单发'].filter(Boolean).join('、')
}

export function mediaCounts(photos, videos) {
  return [photos && photos + ' 张图片', videos && videos + ' 个视频'].filter(Boolean).join('、')
}

// 回执按整组推进，sentPhotos 和 sentVideos 分别统计已发文件数。
export function replyProgress(row) {
  const batches = replyBatches(row)
  let remaining = (row.sentPhotos || 0) + (row.sentVideos || 0)
  let sent = 0
  while (sent < batches.length && remaining >= batches[sent].length) {
    remaining -= batches[sent].length
    sent++
  }
  return { sent, total: batches.length, current: batches[sent] }
}

export function pendingMessage(row) {
  if (!row.postId) return '图文主帖'
  const { sent, current } = replyProgress(row)
  if (!current) return '当前回复'
  const photos = current.filter(id => row.replyPhotoIds?.includes(id)).length
  if (current.length > 1) return '第 ' + (sent + 1) + ' 次回复的整组相册（' + mediaCounts(photos, current.length - photos) + '）'
  if (row.replyBatches) return '第 ' + (sent + 1) + ' 次回复（单发' + (photos ? '图片' : '视频') + '）'
  return photos ? '第 ' + ((row.sentPhotos || 0) + 1) + ' 张回复图片' : '第 ' + ((row.sentVideos || 0) + 1) + ' 个视频'
}

export const validCommentKeyword = value => !!value && /^[\p{L}\p{N}_-]{1,32}$/u.test(value)
