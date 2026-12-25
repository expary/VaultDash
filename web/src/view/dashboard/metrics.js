const clock = new Intl.DateTimeFormat('zh-CN', {
  timeZone: 'Asia/Shanghai', month: '2-digit', day: '2-digit',
  hour: '2-digit', minute: '2-digit', hourCycle: 'h23'
})

export function dateTime(value) {
  return value ? clock.format(new Date(value)) : '—'
}

export function number(value) {
  return value == null ? '—' : value.toLocaleString('zh-CN')
}

export function measure(rows, key) {
  const known = rows.filter((row) => row[key] != null)
  return {
    count: known.length,
    value: known.length ? known.reduce((sum, row) => sum + row[key], 0) : null
  }
}
