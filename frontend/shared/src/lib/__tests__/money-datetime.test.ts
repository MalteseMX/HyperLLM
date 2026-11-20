import { describe, expect, it } from 'vitest'
import { fromDatetimeLocalToUtcIso, formatDurationMs, formatLocalDateTime } from '../datetime'
import { middleTruncate } from '../formatters'
import {
  formatCurrencyAmount,
  formatDecimalMoney,
  formatSignedAdjustmentAmount,
  isValidMoneyInput,
} from '../money'

describe('money formatters (string-exact 10^-8)', () => {
  it('preserves precision without IEEE-754 float loss and trims excess zeros', () => {
    expect(formatDecimalMoney('12.50000000')).toBe('12.50')
    expect(formatDecimalMoney('0.10050000')).toBe('0.1005')
    expect(formatDecimalMoney('0.00000001', { maxDecimals: 8 })).toBe('0.00000001')
    expect(formatDecimalMoney('99999999999.12345678')).toBe('99,999,999,999.12345678')
    expect(formatDecimalMoney('-0.00000000')).toBe('0.00')
    expect(formatDecimalMoney('-1284.50250000')).toBe('-1,284.5025')
  })

  it('formats currency amounts and signed adjustments', () => {
    expect(formatCurrencyAmount('1284.50250000', 'USD')).toBe('$1,284.5025')
    expect(formatCurrencyAmount('-15.00000000', 'USD')).toBe('-$15.00')
    expect(formatCurrencyAmount('42.10000000', 'EUR')).toBe('EUR 42.10')
    expect(formatSignedAdjustmentAmount('credit', '10.50000000', 'USD')).toBe('+$10.50')
    expect(formatSignedAdjustmentAmount('debit', '2.12500000', 'CNY')).toBe('-CNY 2.125')
  })

  it('validates fixed-point money input up to 8 decimals', () => {
    expect(isValidMoneyInput('10')).toBe(true)
    expect(isValidMoneyInput('0.00000001')).toBe(true)
    expect(isValidMoneyInput('0')).toBe(false)
    expect(isValidMoneyInput('0', { allowZero: true })).toBe(true)
    expect(isValidMoneyInput('0.000000001')).toBe(false)
    expect(isValidMoneyInput('-5')).toBe(false)
    expect(isValidMoneyInput('abc')).toBe(false)
  })
})

describe('datetime and string formatters', () => {
  it('formats RFC3339 timestamps as YYYY-MM-DD HH:mm:ss ±HH:MM', () => {
    const formatted = formatLocalDateTime('2026-12-30T18:00:00Z')
    expect(formatted).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2} [+-]\d{2}:\d{2}$/)
    expect(formatLocalDateTime(null)).toBe('—')
    expect(formatLocalDateTime('invalid')).toBe('—')
  })

  it('converts datetime-local values and formats durations', () => {
    const utc = fromDatetimeLocalToUtcIso('2026-12-31T08:30')
    expect(utc).toBeTruthy()
    expect(utc).toMatch(/Z$/)
    expect(formatDurationMs(142)).toBe('142 ms')
    expect(formatDurationMs(4890)).toBe('4.89 s')
  })

  it('truncates long identifiers in the middle', () => {
    expect(middleTruncate('0195f3e0-7c4a-7000-8000-1a2b3c4d5e6f')).toBe('0195f3e0…4d5e6f')
    expect(middleTruncate('short-id')).toBe('short-id')
  })
})
