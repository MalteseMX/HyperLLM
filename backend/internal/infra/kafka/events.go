package kafka

import (
	"time"

	"github.com/google/uuid"
)

const (
	TopicBillingV1       = "hyperllm.billing.v1"
	TopicUsageV1         = "hyperllm.usage.v1"
	GroupWorkerBillingV1 = "hyperllm.worker.billing.v1"
	GroupWorkerUsageV1   = "hyperllm.worker.usage.v1"
)

// BillingSettlementEvent represents a settled gateway request published to
// hyperllm.billing.v1 (partitioned by wallet_id).
type BillingSettlementEvent struct {
	RequestID        uuid.UUID `json:"request_id"`
	WalletID         uuid.UUID `json:"wallet_id"`
	WorkspaceID      uuid.UUID `json:"workspace_id"`
	PriceVersionID   uuid.UUID `json:"price_version_id"`
	InputTokens      uint64    `json:"input_tokens"`
	OutputTokens     uint64    `json:"output_tokens"`
	CacheReadTokens  uint64    `json:"cache_read_tokens"`
	CacheWriteTokens uint64    `json:"cache_write_tokens"`
	UsageSource      string    `json:"usage_source"`
	HeldAmount       string    `json:"held_amount"`
	Amount           string    `json:"amount"`
	OccurredAt       time.Time `json:"occurred_at"`
}

// RequestLogEvent represents a scrubbed request telemetry event published to
// hyperllm.usage.v1 (1:1 snake_case alignment with ClickHouse hyperllm.request_log).
type RequestLogEvent struct {
	RequestID                  uuid.UUID  `json:"request_id"`
	OccurredAt                 time.Time  `json:"occurred_at"`
	WorkspaceID                uuid.UUID  `json:"workspace_id"`
	ProjectID                  *uuid.UUID `json:"project_id"`
	APIKeyID                   *uuid.UUID `json:"api_key_id"`
	WalletID                   *uuid.UUID `json:"wallet_id"`
	InboundProtocol            string     `json:"inbound_protocol"`
	UpstreamProtocol           *string    `json:"upstream_protocol"`
	Model                      string     `json:"model"`
	ProviderID                 *uuid.UUID `json:"provider_id"`
	ProviderModel              *string    `json:"provider_model"`
	Stream                     bool       `json:"stream"`
	StatusCode                 uint16     `json:"status_code"`
	Outcome                    string     `json:"outcome"`
	ErrorType                  *string    `json:"error_type"`
	TTFTMs                     uint32     `json:"ttft_ms"`
	DurationMs                 uint32     `json:"duration_ms"`
	InputTokens                uint64     `json:"input_tokens"`
	OutputTokens               uint64     `json:"output_tokens"`
	CacheReadTokens            uint64     `json:"cache_read_tokens"`
	CacheWriteTokens           uint64     `json:"cache_write_tokens"`
	UsageSource                *string    `json:"usage_source"`
	Amount                     string     `json:"amount"`
	Currency                   *string    `json:"currency"`
	ZDR                        bool       `json:"zdr"`
	RiskFlagged                bool       `json:"risk_flagged"`
	RetentionTier              string     `json:"retention_tier"`
	ArchiveBucket              *string    `json:"archive_bucket"`
	ArchiveKey                 *string    `json:"archive_key"`
	ArchiveOffset              uint64     `json:"archive_offset"`
	ArchiveLength              uint32     `json:"archive_length"`
	ArchiveRecordOffset        uint32     `json:"archive_record_offset"`
	ArchiveRecordLength        uint32     `json:"archive_record_length"`
	RequestArchiveKey          *string    `json:"request_archive_key"`
	RequestArchiveOffset       uint64     `json:"request_archive_offset"`
	RequestArchiveLength       uint32     `json:"request_archive_length"`
	RequestArchiveRecordOffset uint32     `json:"request_archive_record_offset"`
	RequestArchiveRecordLength uint32     `json:"request_archive_record_length"`
}
