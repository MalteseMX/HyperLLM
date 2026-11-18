package requestlog

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/clickhouse"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
)

// QueryStore abstracts ClickHouse request_log reads.
type QueryStore interface {
	QueryRequestLogs(ctx context.Context, filter clickhouse.RequestLogFilter) ([]clickhouse.RequestLogRow, bool, error)
}

// WorkspaceChecker verifies workspace existence before querying telemetry.
type WorkspaceChecker interface {
	GetWorkspaceByID(ctx context.Context, q interface{}, id uuid.UUID) (domain.Workspace, error)
}

// AdminLogItem is the full telemetry view returned to platform operators.
type AdminLogItem struct {
	RequestID        uuid.UUID
	OccurredAt       time.Time
	WorkspaceID      uuid.UUID
	ProjectID        *uuid.UUID
	APIKeyID         *uuid.UUID
	WalletID         *uuid.UUID
	InboundProtocol  string
	UpstreamProtocol *string
	Model            string
	ProviderID       *uuid.UUID
	ProviderModel    *string
	Stream           bool
	StatusCode       uint16
	Outcome          string
	ErrorType        *string
	TTFTMs           uint32
	DurationMs       uint32
	InputTokens      uint64
	OutputTokens     uint64
	CacheReadTokens  uint64
	CacheWriteTokens uint64
	UsageSource      *string
	Amount           string
	Currency         *string
	ZDR              bool
	RiskFlagged      bool
	RetentionTier    string
	HasArchive       bool
}

// ConsoleLogItem is the tenant-safe view omitting upstream provider_id,
// provider_model, wallet_id, and archive pointers.
type ConsoleLogItem struct {
	RequestID        uuid.UUID
	OccurredAt       time.Time
	WorkspaceID      uuid.UUID
	ProjectID        *uuid.UUID
	APIKeyID         *uuid.UUID
	InboundProtocol  string
	UpstreamProtocol *string
	Model            string
	Stream           bool
	StatusCode       uint16
	Outcome          string
	ErrorType        *string
	TTFTMs           uint32
	DurationMs       uint32
	InputTokens      uint64
	OutputTokens     uint64
	CacheReadTokens  uint64
	CacheWriteTokens uint64
	UsageSource      *string
	Amount           string
	Currency         *string
	ZDR              bool
	RiskFlagged      bool
	RetentionTier    string
}

// Service implements scrubbed request log queries shared by Admin and Console.
type Service struct {
	tenants *postgres.TenantRepo
	ch      QueryStore
}

func NewService(tenants *postgres.TenantRepo, ch QueryStore) *Service {
	return &Service{tenants: tenants, ch: ch}
}

func (s *Service) ListAdmin(ctx context.Context, filter clickhouse.RequestLogFilter) ([]AdminLogItem, bool, error) {
	rows, hasMore, err := s.queryRows(ctx, filter)
	if err != nil {
		return nil, false, err
	}
	items := make([]AdminLogItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, AdminLogItem{
			RequestID:        r.RequestID,
			OccurredAt:       r.OccurredAt,
			WorkspaceID:      r.WorkspaceID,
			ProjectID:        r.ProjectID,
			APIKeyID:         r.APIKeyID,
			WalletID:         r.WalletID,
			InboundProtocol:  r.InboundProtocol,
			UpstreamProtocol: r.UpstreamProtocol,
			Model:            r.Model,
			ProviderID:       r.ProviderID,
			ProviderModel:    r.ProviderModel,
			Stream:           r.Stream,
			StatusCode:       r.StatusCode,
			Outcome:          r.Outcome,
			ErrorType:        r.ErrorType,
			TTFTMs:           r.TTFTMs,
			DurationMs:       r.DurationMs,
			InputTokens:      r.InputTokens,
			OutputTokens:     r.OutputTokens,
			CacheReadTokens:  r.CacheReadTokens,
			CacheWriteTokens: r.CacheWriteTokens,
			UsageSource:      r.UsageSource,
			Amount:           r.Amount,
			Currency:         r.Currency,
			ZDR:              r.ZDR,
			RiskFlagged:      r.RiskFlagged,
			RetentionTier:    r.RetentionTier,
			HasArchive:       r.ArchiveKey != nil && *r.ArchiveKey != "" && r.ArchiveLength > 0,
		})
	}
	return items, hasMore, nil
}

func (s *Service) ListConsole(ctx context.Context, filter clickhouse.RequestLogFilter) ([]ConsoleLogItem, bool, error) {
	rows, hasMore, err := s.queryRows(ctx, filter)
	if err != nil {
		return nil, false, err
	}
	items := make([]ConsoleLogItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, ConsoleLogItem{
			RequestID:        r.RequestID,
			OccurredAt:       r.OccurredAt,
			WorkspaceID:      r.WorkspaceID,
			ProjectID:        r.ProjectID,
			APIKeyID:         r.APIKeyID,
			InboundProtocol:  r.InboundProtocol,
			UpstreamProtocol: r.UpstreamProtocol,
			Model:            r.Model,
			Stream:           r.Stream,
			StatusCode:       r.StatusCode,
			Outcome:          r.Outcome,
			ErrorType:        r.ErrorType,
			TTFTMs:           r.TTFTMs,
			DurationMs:       r.DurationMs,
			InputTokens:      r.InputTokens,
			OutputTokens:     r.OutputTokens,
			CacheReadTokens:  r.CacheReadTokens,
			CacheWriteTokens: r.CacheWriteTokens,
			UsageSource:      r.UsageSource,
			Amount:           r.Amount,
			Currency:         r.Currency,
			ZDR:              r.ZDR,
			RiskFlagged:      r.RiskFlagged,
			RetentionTier:    r.RetentionTier,
		})
	}
	return items, hasMore, nil
}

func (s *Service) queryRows(ctx context.Context, filter clickhouse.RequestLogFilter) ([]clickhouse.RequestLogRow, bool, error) {
	if filter.Offset < 0 {
		return nil, false, domain.NewError(domain.ErrValidation, "offset must be non-negative")
	}
	if filter.From != nil && filter.To != nil && filter.From.After(*filter.To) {
		return nil, false, domain.NewError(domain.ErrValidation, "from must not be after to")
	}
	if s.tenants != nil {
		if _, err := s.tenants.GetWorkspaceByID(ctx, nil, filter.WorkspaceID); err != nil {
			return nil, false, err
		}
	}
	if s.ch == nil {
		return nil, false, domain.NewError(domain.ErrServiceUnavailable, "request log store unavailable")
	}
	return s.ch.QueryRequestLogs(ctx, filter)
}
