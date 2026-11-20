function pad2(n: number): string {
  return String(n).padStart(2, '0')
}

function formatTimezoneOffset(offsetMinutesWest: number): string {
  // Date.prototype.getTimezoneOffset returns minutes WEST of UTC (e.g. -480 for UTC+08:00).
  const eastMinutes = -offsetMinutesWest
  const sign = eastMinutes >= 0 ? '+' : '-'
  const abs = Math.abs(eastMinutes)
  const hh = Math.floor(abs / 60)
  const mm = abs % 60
  return `${sign}${pad2(hh)}:${pad2(mm)}`
}

/**
 * Formats an ISO-8601/RFC-3339 timestamp to absolute local time:
 * "YYYY-MM-DD HH:mm:ss +08:00" per control-plane spec.
 */
export function formatLocalDateTime(iso: string | Date | null | undefined): string {
  if (!iso) {
    return '—'
  }
  const d = iso instanceof Date ? iso : new Date(iso)
  if (Number.isNaN(d.getTime())) {
    return '—'
  }
  const yyyy = d.getFullYear()
  const mm = pad2(d.getMonth() + 1)
  const dd = pad2(d.getDate())
  const hh = pad2(d.getHours())
  const mi = pad2(d.getMinutes())
  const ss = pad2(d.getSeconds())
  const tz = formatTimezoneOffset(d.getTimezoneOffset())
  return `${yyyy}-${mm}-${dd} ${hh}:${mi}:${ss} ${tz}`
}

/**
 * Formats a Date into HTML <input type="datetime-local"> string (YYYY-MM-DDTHH:mm).
 */
export function toDatetimeLocalInput(value: string | Date = new Date()): string {
  const d = value instanceof Date ? value : new Date(value)
  if (Number.isNaN(d.getTime())) {
    return ''
  }
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}T${pad2(d.getHours())}:${pad2(d.getMinutes())}`
}

/**
 * Converts a local <input type="datetime-local"> value into RFC 3339 UTC string.
 */
export function fromDatetimeLocalToUtcIso(localValue: string): string | undefined {
  const trimmed = localValue.trim()
  if (!trimmed) {
    return undefined
  }
  const d = new Date(trimmed)
  if (Number.isNaN(d.getTime())) {
    return undefined
  }
  return d.toISOString()
}

export function formatDurationMs(ms: number | null | undefined): string {
  if (ms === null || ms === undefined || !Number.isFinite(ms)) {
    return '—'
  }
  if (ms < 1000) {
    return `${Math.round(ms)} ms`
  }
  return `${(ms / 1000).toFixed(2)} s`
}
