/**
 * String-exact fixed-point money formatters (10^-8 precision).
 * Never converts backend decimal strings through IEEE-754 float64.
 */

export interface FormatDecimalOptions {
  minDecimals?: number
  maxDecimals?: number
  grouping?: boolean
}

const DECIMAL_MONEY_REGEX = /^([+-])?(\d+)(?:\.(\d+))?$/
const NON_NEGATIVE_MONEY_INPUT_REGEX = /^\d+(?:\.\d{1,8})?$/

export function isValidMoneyInput(raw: string, options?: { allowZero?: boolean }): boolean {
  const trimmed = raw.trim()
  if (!NON_NEGATIVE_MONEY_INPUT_REGEX.test(trimmed)) {
    return false
  }
  if (options?.allowZero) {
    return true
  }
  // Reject "0", "0.00", etc. without floating point parsing.
  return /[1-9]/.test(trimmed)
}

export function formatDecimalMoney(
  raw: string | null | undefined,
  options: FormatDecimalOptions = {},
): string {
  const minDecimals = Math.max(0, options.minDecimals ?? 2)
  const maxDecimals = Math.max(minDecimals, options.maxDecimals ?? 8)
  const grouping = options.grouping ?? true

  if (!raw) {
    return minDecimals > 0 ? `0.${'0'.repeat(minDecimals)}` : '0'
  }
  const trimmed = raw.trim()
  const match = DECIMAL_MONEY_REGEX.exec(trimmed)
  if (!match) {
    return trimmed
  }

  const sign = match[1] === '-' ? '-' : ''
  const intDigitsRaw = match[2].replace(/^0+(?=\d)/, '') || '0'
  const fracRaw = (match[3] ?? '').slice(0, maxDecimals)

  // Trim trailing zeros down to minDecimals without altering any significant digit.
  let end = fracRaw.length
  while (end > minDecimals && fracRaw[end - 1] === '0') {
    end--
  }
  let frac = fracRaw.slice(0, end)
  if (frac.length < minDecimals) {
    frac = frac.padEnd(minDecimals, '0')
  }

  const isZero = intDigitsRaw === '0' && !/[1-9]/.test(frac)
  const effectiveSign = isZero ? '' : sign
  const intFormatted = grouping
    ? intDigitsRaw.replace(/\B(?=(\d{3})+(?!\d))/g, ',')
    : intDigitsRaw

  return frac.length > 0 ? `${effectiveSign}${intFormatted}.${frac}` : `${effectiveSign}${intFormatted}`
}

export function formatCurrencyAmount(
  raw: string | null | undefined,
  currency?: string | null,
  options?: FormatDecimalOptions,
): string {
  const formatted = formatDecimalMoney(raw, options)
  const code = (currency || 'USD').trim().toUpperCase()
  const negative = formatted.startsWith('-')
  const absFormatted = negative ? formatted.slice(1) : formatted

  if (code === 'USD') {
    return negative ? `-$${absFormatted}` : `$${absFormatted}`
  }
  return negative ? `-${code} ${absFormatted}` : `${code} ${absFormatted}`
}

export function formatSignedAdjustmentAmount(
  direction: 'credit' | 'debit',
  raw: string | null | undefined,
  currency?: string | null,
): string {
  const base = formatCurrencyAmount(raw, currency, { minDecimals: 2, maxDecimals: 8 })
  const unsigned = base.startsWith('-') ? base.slice(1) : base
  return direction === 'credit' ? `+${unsigned}` : `-${unsigned}`
}

export function formatCompactCount(value: number | null | undefined): string {
  if (value === null || value === undefined || !Number.isFinite(value)) {
    return '0'
  }
  return new Intl.NumberFormat('zh-CN').format(value)
}
