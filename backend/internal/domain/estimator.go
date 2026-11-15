package domain

import (
	"encoding/binary"
	"math/bits"
)

// CountUTF8CodePoints counts Unicode code points in UTF-8 bytes without decoding
// runes, using 8-byte SWAR counting of continuation bytes ((b & 0xC0) == 0x80).
func CountUTF8CodePoints(b []byte) int {
	n := len(b)
	continuations := 0
	i := 0
	for limit := n &^ 7; i < limit; i += 8 {
		w := binary.LittleEndian.Uint64(b[i : i+8])
		continuations += bits.OnesCount64(w & (^w << 1) & 0x8080808080808080)
	}
	for ; i < n; i++ {
		if (b[i] & 0xC0) == 0x80 {
			continuations++
		}
	}
	return n - continuations
}

// EstimatorConfig configures pre-reservation and partial fallback usage estimation.
type EstimatorConfig struct {
	CharsPerToken       int
	CacheHitRateBps     int
	DefaultOutputTokens uint64
}

// DefaultEstimatorConfig returns the specification defaults (4 chars/token, 95% cache hit, 1000 output tokens).
func DefaultEstimatorConfig() EstimatorConfig {
	return EstimatorConfig{
		CharsPerToken:       4,
		CacheHitRateBps:     9500,
		DefaultOutputTokens: 1000,
	}
}

// BillingEstimator estimates pre-reserve and partial fallback TokenUsage.
type BillingEstimator struct {
	cfg EstimatorConfig
}

// NewBillingEstimator constructs a BillingEstimator, applying defaults for an
// empty config or invalid field values.
func NewBillingEstimator(cfg EstimatorConfig) BillingEstimator {
	defaults := DefaultEstimatorConfig()
	if cfg == (EstimatorConfig{}) {
		return BillingEstimator{cfg: defaults}
	}
	if cfg.CharsPerToken <= 0 {
		cfg.CharsPerToken = defaults.CharsPerToken
	}
	if cfg.CacheHitRateBps < 0 || cfg.CacheHitRateBps > 10000 {
		cfg.CacheHitRateBps = defaults.CacheHitRateBps
	}
	if cfg.DefaultOutputTokens == 0 {
		cfg.DefaultOutputTokens = defaults.DefaultOutputTokens
	}
	return BillingEstimator{cfg: cfg}
}

// EstimateInputTokens approximates total input tokens from raw UTF-8 request bytes.
func (e BillingEstimator) EstimateInputTokens(body []byte) uint64 {
	codePoints := CountUTF8CodePoints(body)
	cpt := e.cfg.CharsPerToken
	est := (codePoints + cpt - 1) / cpt
	if est < 1 {
		return 1
	}
	return uint64(est)
}

// EstimateReserveUsage splits estimated input tokens into net input and optimistic cache read.
func (e BillingEstimator) EstimateReserveUsage(body []byte) TokenUsage {
	estTotalInput := e.EstimateInputTokens(body)
	estCacheRead := (estTotalInput*uint64(e.cfg.CacheHitRateBps) + 5000) / 10000
	if estCacheRead > estTotalInput {
		estCacheRead = estTotalInput
	}
	return TokenUsage{
		InputTokens:     estTotalInput - estCacheRead,
		OutputTokens:    e.cfg.DefaultOutputTokens,
		CacheReadTokens: estCacheRead,
	}
}

// EstimatePartialUsage computes fallback usage when a client disconnects mid-stream
// after receiving outputText bytes.
func (e BillingEstimator) EstimatePartialUsage(requestBody, outputBytes []byte) TokenUsage {
	usage := e.EstimateReserveUsage(requestBody)
	if len(outputBytes) == 0 {
		usage.OutputTokens = 0
		return usage
	}
	outCodePoints := CountUTF8CodePoints(outputBytes)
	cpt := e.cfg.CharsPerToken
	outTokens := (outCodePoints + cpt - 1) / cpt
	if outTokens < 1 {
		outTokens = 1
	}
	usage.OutputTokens = uint64(outTokens)
	return usage
}
