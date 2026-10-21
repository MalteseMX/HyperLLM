const dateTimeFormatter = new Intl.DateTimeFormat('zh-CN', {
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  hourCycle: 'h23',
})

function timezoneOffset(date: Date): string {
  const minutes = -date.getTimezoneOffset()
  const sign = minutes >= 0 ? '+' : '-'
  const absolute = Math.abs(minutes)
  const hours = String(Math.floor(absolute / 60)).padStart(2, '0')
  const rest = String(absolute % 60).padStart(2, '0')
  return `${sign}${hours}:${rest}`
}

export function formatDateTime(value: string | null | undefined): string {
  if (!value) {
    return '—'
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  return `${dateTimeFormatter.format(date)} ${timezoneOffset(date)}`
}

export function formatMoney(
  value: string | number | null | undefined,
  currency?: string,
): string {
  if (value === null || value === undefined || value === '') {
    return '—'
  }
  const amount = typeof value === 'number' ? value : Number(value)
  if (!Number.isFinite(amount)) {
    return String(value)
  }
  const formatted = amount.toLocaleString('zh-CN', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 8,
  })
  return currency ? `${formatted} ${currency}` : formatted
}

export function formatCount(value: number | null | undefined): string {
  if (value === null || value === undefined) {
    return '—'
  }
  return value.toLocaleString('zh-CN')
}

export function shortId(value: string | null | undefined): string {
  if (!value) {
    return '—'
  }
  return value.length > 12 ? `${value.slice(0, 8)}…` : value
}

export function formatJson(value: unknown): string {
  if (value === null || value === undefined) {
    return '—'
  }
  return JSON.stringify(value, null, 2)
}
