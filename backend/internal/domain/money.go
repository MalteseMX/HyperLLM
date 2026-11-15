// Package domain contains pure business entities and rules.
package domain

import (
	"fmt"
	"math"
	"math/bits"
	"strconv"
	"strings"
)

// Money is an amount in units of one hundred-millionth of a currency unit.
type Money int64

const (
	MoneyScale     int64  = 100_000_000 // 1.00000000 = 10^8最小单位
	perMillionDiv  uint64 = 1_000_000
	perMillionHalf uint64 = 500_000 // HALF_UP rounding offset
)

// TokenUsage holds non-overlapping billing token counts.
type TokenUsage struct {
	InputTokens      uint64
	OutputTokens     uint64
	CacheReadTokens  uint64
	CacheWriteTokens uint64
}

// ParseMoney converts a decimal string (up to 8 fractional digits) into fixed-point
// Money without using floating-point arithmetic.
func ParseMoney(raw string) (Money, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, NewError(ErrValidation, "amount is required")
	}

	negative := false
	switch s[0] {
	case '-':
		negative = true
		s = s[1:]
	case '+':
		s = s[1:]
	}
	if s == "" {
		return 0, NewError(ErrValidation, "invalid decimal amount")
	}

	var intPart, fracPart string
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		intPart = s[:dot]
		fracPart = s[dot+1:]
		if strings.IndexByte(fracPart, '.') >= 0 || fracPart == "" {
			return 0, NewError(ErrValidation, "invalid decimal amount")
		}
		if len(fracPart) > 8 {
			return 0, NewError(ErrValidation, "decimal amount supports at most 8 fractional digits")
		}
	} else {
		intPart = s
	}
	if intPart == "" {
		return 0, NewError(ErrValidation, "invalid decimal amount")
	}

	for i := 0; i < len(intPart); i++ {
		if intPart[i] < '0' || intPart[i] > '9' {
			return 0, NewError(ErrValidation, "invalid decimal amount")
		}
	}
	for i := 0; i < len(fracPart); i++ {
		if fracPart[i] < '0' || fracPart[i] > '9' {
			return 0, NewError(ErrValidation, "invalid decimal amount")
		}
	}

	whole, err := strconv.ParseUint(intPart, 10, 64)
	if err != nil {
		return 0, NewError(ErrValidation, "decimal amount out of range")
	}
	var frac uint64
	if fracPart != "" {
		padded := fracPart + strings.Repeat("0", 8-len(fracPart))
		frac, err = strconv.ParseUint(padded, 10, 64)
		if err != nil {
			return 0, NewError(ErrValidation, "invalid decimal fraction")
		}
	}

	hi, lo := bits.Mul64(whole, uint64(MoneyScale))
	if hi != 0 {
		return 0, NewError(ErrValidation, "decimal amount out of range")
	}
	mag, carry := bits.Add64(lo, frac, 0)
	if carry != 0 {
		return 0, NewError(ErrValidation, "decimal amount out of range")
	}

	if negative {
		if mag == uint64(math.MaxInt64)+1 {
			return Money(math.MinInt64), nil
		}
		if mag > uint64(math.MaxInt64)+1 {
			return 0, NewError(ErrValidation, "decimal amount out of range")
		}
		return Money(-int64(mag)), nil
	}

	if mag > uint64(math.MaxInt64) {
		return 0, NewError(ErrValidation, "decimal amount out of range")
	}
	return Money(int64(mag)), nil
}

// String formats Money as an exact 8-decimal-place string.
func (m Money) String() string {
	v := int64(m)
	negative := v < 0
	var mag uint64
	if negative {
		// Cast to uint64 before negating so math.MinInt64 does not overflow.
		mag = uint64(-v)
	} else {
		mag = uint64(v)
	}

	whole := mag / uint64(MoneyScale)
	frac := mag % uint64(MoneyScale)
	if negative {
		return fmt.Sprintf("-%d.%08d", whole, frac)
	}
	return fmt.Sprintf("%d.%08d", whole, frac)
}

// CalculateCost computes total request cost in 128-bit unsigned arithmetic with
// a single HALF_UP division by 1,000,000.
func CalculateCost(p PriceVersion, u TokenUsage) Money {
	var sumHi, sumLo uint64
	addComponent := func(ratePerMillion Money, tokens uint64) {
		if ratePerMillion <= 0 || tokens == 0 {
			return
		}
		hi, lo := bits.Mul64(uint64(ratePerMillion), tokens)
		var carry uint64
		sumLo, carry = bits.Add64(sumLo, lo, 0)
		sumHi, _ = bits.Add64(sumHi, hi, carry)
	}

	addComponent(p.InputPerMillion, u.InputTokens)
	addComponent(p.OutputPerMillion, u.OutputTokens)
	addComponent(p.CacheReadPerMillion, u.CacheReadTokens)
	addComponent(p.CacheWritePerMillion, u.CacheWriteTokens)

	var carry uint64
	sumLo, carry = bits.Add64(sumLo, perMillionHalf, 0)
	sumHi, _ = bits.Add64(sumHi, 0, carry)

	quotient, _ := bits.Div64(sumHi, sumLo, perMillionDiv)
	return Money(quotient)
}

// CanReserve enforces the admission policy matching hold_reserve.lua:
// negative available balances are unconditionally rejected.
func CanReserve(available, systemAdmissionLimit, estimatedCost Money) bool {
	if available < 0 {
		return false
	}
	if estimatedCost <= 0 {
		return true
	}
	if systemAdmissionLimit < 0 {
		return available >= estimatedCost
	}
	// Compare using uint64 to avoid int64 overflow when adding limit.
	sum := uint64(available) + uint64(systemAdmissionLimit)
	return sum >= uint64(estimatedCost)
}
