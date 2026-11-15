// Package domain contains pure business entities and rules.
package domain

// Money is an amount in units of one hundred-millionth of a currency unit.
type Money int64

const MoneyScale int64 = 100_000_000
