import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { formatDecimalAmount } from '../src/lib/money.ts'

test('formats decimal strings without floating point precision loss', () => {
  assert.equal(formatDecimalAmount('12345678901234567890.123456789', 'USD'), '12,345,678,901,234,567,890.123456789 USD')
  assert.equal(formatDecimalAmount('0.00000001', 'USD'), '0.00000001 USD')
  assert.equal(formatDecimalAmount('-10.5000', 'USD'), '-10.50 USD')
  assert.equal(formatDecimalAmount('0', 'USD'), '0.00 USD')
})
