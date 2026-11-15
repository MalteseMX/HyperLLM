package domain

import (
	"errors"
	"math"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestParseMoneyAndString(t *testing.T) {
	cases := []struct {
		raw     string
		want    Money
		wantStr string
	}{
		{raw: "0", want: 0, wantStr: "0.00000000"},
		{raw: "1", want: 100_000_000, wantStr: "1.00000000"},
		{raw: "12.5", want: 1_250_000_000, wantStr: "12.50000000"},
		{raw: "0.10050000", want: 10_050_000, wantStr: "0.10050000"},
		{raw: "-0.5", want: -50_000_000, wantStr: "-0.50000000"},
		{raw: "-92233720368.54775808", want: Money(math.MinInt64), wantStr: "-92233720368.54775808"},
		{raw: "92233720368.54775807", want: Money(math.MaxInt64), wantStr: "92233720368.54775807"},
	}

	for _, tc := range cases {
		got, err := ParseMoney(tc.raw)
		if err != nil {
			t.Fatalf("ParseMoney(%q) unexpected error: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("ParseMoney(%q) = %d, want %d", tc.raw, got, tc.want)
		}
		if got.String() != tc.wantStr {
			t.Fatalf("Money(%d).String() = %q, want %q", got, got.String(), tc.wantStr)
		}
	}

	invalid := []string{"", " ", "-", ".", "1.", ".5", "1.123456789", "1.2.3", "abc", "92233720368.54775808"}
	for _, raw := range invalid {
		if _, err := ParseMoney(raw); !errors.Is(err, ErrValidation) {
			t.Fatalf("ParseMoney(%q) err = %v, want ErrValidation", raw, err)
		}
	}
}

func TestCalculateCost128BitPrecisionAndHalfUp(t *testing.T) {
	price := PriceVersion{
		InputPerMillion:      300_000_000,   // $3.00 / 1M
		OutputPerMillion:     1_500_000_000, // $15.00 / 1M
		CacheReadPerMillion:  30_000_000,    // $0.30 / 1M
		CacheWritePerMillion: 375_000_000,   // $3.75 / 1M
	}

	usage := TokenUsage{
		InputTokens:      95_000,
		OutputTokens:     1_000,
		CacheReadTokens:  5_000,
		CacheWriteTokens: 0,
	}
	// 95k * 3/1M = 0.285; 1k * 15/1M = 0.015; 5k * 0.30/1M = 0.0015 -> 0.30150000
	got := CalculateCost(price, usage)
	if want := Money(30_150_000); got != want {
		t.Fatalf("CalculateCost = %s, want %s", got, want)
	}

	// HALF_UP test: 1 token at 500_000 ($0.005 / 1M) -> 500_000 / 1_000_000 = 0.5 -> rounds to 1 unit.
	halfPrice := PriceVersion{InputPerMillion: 500_000}
	if got := CalculateCost(halfPrice, TokenUsage{InputTokens: 1}); got != 1 {
		t.Fatalf("HALF_UP cost = %d, want 1", got)
	}

	// 128-bit intermediate overflow resistance: rate*tokens > math.MaxUint64 without overflowing final Money.
	hugeRate := PriceVersion{InputPerMillion: 1_000_000_000_000} // $10,000 / 1M
	gotHuge := CalculateCost(hugeRate, TokenUsage{InputTokens: 50_000_000})
	if want := Money(50_000_000_000_000); gotHuge != want {
		t.Fatalf("huge cost = %d, want %d", gotHuge, want)
	}
}

func TestCanReservePolicy(t *testing.T) {
	if CanReserve(-1, 1000, 1) {
		t.Fatal("negative balance must be unconditionally rejected")
	}
	if !CanReserve(0, 100, 100) {
		t.Fatal("zero balance + positive admission limit should allow within limit")
	}
	if CanReserve(50, 49, 100) {
		t.Fatal("50 + 49 < 100 must be rejected")
	}
	if !CanReserve(Money(math.MaxInt64), Money(math.MaxInt64), 10) {
		t.Fatal("large positive balances should not overflow")
	}
}

func TestCountUTF8CodePointsAndEstimator(t *testing.T) {
	samples := []string{
		"",
		"hello",
		"hello world 12345678",
		"你好世界，HyperLLM 测试 🚀✨",
		strings.Repeat("中a文b🎉", 17),
	}

	for _, s := range samples {
		got := CountUTF8CodePoints([]byte(s))
		want := utf8.RuneCountInString(s)
		if got != want {
			t.Fatalf("CountUTF8CodePoints(%q) = %d, want %d", s, got, want)
		}
	}

	est := NewBillingEstimator(EstimatorConfig{})
	usage := est.EstimateReserveUsage([]byte(strings.Repeat("a", 400)))
	if usage.InputTokens != 5 || usage.CacheReadTokens != 95 || usage.OutputTokens != 1000 {
		t.Fatalf("unexpected estimated reserve usage: %+v", usage)
	}

	partial := est.EstimatePartialUsage([]byte(strings.Repeat("a", 400)), []byte("12345"))
	if partial.OutputTokens != 2 || partial.InputTokens != 5 || partial.CacheReadTokens != 95 {
		t.Fatalf("unexpected partial usage: %+v", partial)
	}
}

func TestNormalizeEmailCurrencyAndBaseURL(t *testing.T) {
	email, err := NormalizeEmail("  Admin@Example.COM ")
	if err != nil || email != "admin@example.com" {
		t.Fatalf("NormalizeEmail got (%q, %v)", email, err)
	}
	if _, err := NormalizeEmail("bad@@example.com"); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for bad email, got %v", err)
	}

	if cur, err := ValidateCurrency("USD"); err != nil || cur != "USD" {
		t.Fatalf("ValidateCurrency got (%q, %v)", cur, err)
	}
	if _, err := ValidateCurrency("usd"); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for lowercase currency")
	}

	urlCases := []struct {
		in   string
		want string
	}{
		{"https://api.openai.com", "https://api.openai.com/v1"},
		{"https://api.openai.com/", "https://api.openai.com/v1"},
		{"https://proxy.example.com/openai/v1/", "https://proxy.example.com/openai/v1"},
		{"https://api.anthropic.com/v1", "https://api.anthropic.com/v1"},
	}
	for _, tc := range urlCases {
		got, err := NormalizeProviderBaseURL(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("NormalizeProviderBaseURL(%q) = (%q, %v), want %q", tc.in, got, err, tc.want)
		}
	}
}
