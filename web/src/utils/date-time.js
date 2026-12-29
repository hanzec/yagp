const minutes = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'short', timeStyle: 'short' })
const seconds = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'short', timeStyle: 'medium', hour12: false })

function format(value, formatter, fallback) {
  if (value == null || value === '') return fallback
  const timestamp = new Date(value).getTime()
  return Number.isNaN(timestamp) ? fallback : formatter.format(timestamp)
}

export const formatTime = value => format(value, minutes, '—')
export const formatDateTime = (value, fallback = '—') => format(value, seconds, fallback)
