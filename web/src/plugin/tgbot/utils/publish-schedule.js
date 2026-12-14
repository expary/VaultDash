// 一条订阅只对应一个目标，计划中只统计主帖。
export const dailyPosts = schedule => schedule.reduce((sum, slot) => sum + slot.count, 0)

export function scheduleDescription(schedule) {
  return schedule.map(({ time, count }) => time + ' 发 ' + count + ' 帖').join('、')
}

export function scheduleError(schedule) {
  if (!schedule.length || schedule.length > 24) return '每天可设置 1 至 24 个发布时间'
  const seen = new Set()
  for (const { time, count } of schedule) {
    if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(time)) return '请填写完整的北京时间'
    if (seen.has(time)) return '发布时间 ' + time + ' 重复，请修改或合并'
    seen.add(time)
    if (!Number.isInteger(count) || count < 1 || count > 1000) return '每次的主帖数须为 1 至 1000 的整数'
  }
  return ''
}
