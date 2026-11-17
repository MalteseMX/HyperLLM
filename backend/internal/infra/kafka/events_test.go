package kafka

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestEventsUseSnakeCaseJSON(t *testing.T) {
	now := time.Date(2026, 12, 30, 4, 0, 5, 0, time.UTC)
	billing := BillingSettlementEvent{
		RequestID:        uuid.New(),
		WalletID:         uuid.New(),
		WorkspaceID:      uuid.New(),
		PriceVersionID:   uuid.New(),
		InputTokens:      95000,
		OutputTokens:     1000,
		CacheReadTokens:  5000,
		CacheWriteTokens: 0,
		UsageSource:      "upstream",
		HeldAmount:       "0.10525000",
		Amount:           "0.10050000",
		OccurredAt:       now,
	}

	rawBilling, err := json.Marshal(billing)
	if err != nil {
		t.Fatal(err)
	}
	var billingMap map[string]any
	if err := json.Unmarshal(rawBilling, &billingMap); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"request_id", "wallet_id", "workspace_id", "price_version_id",
		"input_tokens", "output_tokens", "cache_read_tokens", "cache_write_tokens",
		"usage_source", "held_amount", "amount", "occurred_at",
	} {
		if _, ok := billingMap[key]; !ok {
			t.Fatalf("missing billing snake_case field %q in %s", key, rawBilling)
		}
	}

	reqLog := RequestLogEvent{
		RequestID:       uuid.New(),
		OccurredAt:      now,
		WorkspaceID:     uuid.New(),
		InboundProtocol: "anthropic_messages",
		Model:           "claude-sonnet-4-5",
		Stream:          true,
		StatusCode:      200,
		Outcome:         "success",
		Amount:          "0.10050000",
		RetentionTier:   "standard",
	}
	rawUsage, err := json.Marshal(reqLog)
	if err != nil {
		t.Fatal(err)
	}
	var usageMap map[string]any
	if err := json.Unmarshal(rawUsage, &usageMap); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"request_id", "occurred_at", "workspace_id", "inbound_protocol",
		"status_code", "retention_tier", "archive_record_offset", "request_archive_record_length",
	} {
		if _, ok := usageMap[key]; !ok {
			t.Fatalf("missing request_log snake_case field %q in %s", key, rawUsage)
		}
	}
}
