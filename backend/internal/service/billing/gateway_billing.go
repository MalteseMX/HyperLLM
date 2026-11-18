package billing

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/kafka"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/redis"
)

// GatewayHoldStore abstracts Redis hold operations used by the gateway data plane.
type GatewayHoldStore interface {
	ReserveHold(ctx context.Context, workspaceID, requestID uuid.UUID, estimated, systemLimit domain.Money, loader redis.WalletBalanceLoader) error
	SettleHold(ctx context.Context, workspaceID, requestID uuid.UUID, actual domain.Money) error
	ReleaseHold(ctx context.Context, workspaceID, requestID uuid.UUID) error
}

// BillingPublisher abstracts async and sync Kafka billing event publication.
type BillingPublisher interface {
	ProduceBillingAsync(ctx context.Context, event kafka.BillingSettlementEvent, onFailure func(payload []byte, err error))
	ProduceBillingSync(ctx context.Context, walletID uuid.UUID, payload []byte) error
}

// SettlementInput captures finalized request billing metadata.
type SettlementInput struct {
	RequestID   uuid.UUID
	WalletID    uuid.UUID
	WorkspaceID uuid.UUID
	Price       domain.PriceVersion
	Usage       domain.TokenUsage
	UsageSource domain.UsageSource
	HeldAmount  domain.Money
	OccurredAt  time.Time
}

// GatewayService coordinates real-time hold/settle/release and WAL-backed settlement events.
type GatewayService struct {
	holds       GatewayHoldStore
	wallets     *postgres.WalletRepo
	publisher   BillingPublisher
	wal         *BillingWAL
	systemLimit domain.Money
	logger      *slog.Logger
}

func NewGatewayService(
	holds GatewayHoldStore,
	wallets *postgres.WalletRepo,
	publisher BillingPublisher,
	wal *BillingWAL,
	systemLimit domain.Money,
	logger *slog.Logger,
) *GatewayService {
	if logger == nil {
		logger = slog.Default()
	}
	return &GatewayService{
		holds:       holds,
		wallets:     wallets,
		publisher:   publisher,
		wal:         wal,
		systemLimit: systemLimit,
		logger:      logger,
	}
}

func (s *GatewayService) Reserve(ctx context.Context, workspaceID, requestID uuid.UUID, estimatedCost domain.Money) error {
	if s.wal != nil && s.wal.IsBackpressured() {
		return domain.NewError(domain.ErrOverloaded, "billing wal backlog limit exceeded")
	}

	loader := func(loadCtx context.Context, wsID uuid.UUID) (domain.Money, error) {
		w, err := s.wallets.GetByWorkspaceID(loadCtx, nil, wsID)
		if err != nil {
			return 0, err
		}
		return w.Balance, nil
	}

	return s.holds.ReserveHold(ctx, workspaceID, requestID, estimatedCost, s.systemLimit, loader)
}

func (s *GatewayService) Settle(ctx context.Context, in SettlementInput) domain.Money {
	actual := domain.CalculateCost(in.Price, in.Usage)
	if err := s.holds.SettleHold(ctx, in.WorkspaceID, in.RequestID, actual); err != nil {
		s.logger.ErrorContext(ctx, "failed to settle redis hold",
			"request_id", in.RequestID,
			"workspace_id", in.WorkspaceID,
			"error", err,
		)
	}

	occurred := in.OccurredAt
	if occurred.IsZero() {
		occurred = time.Now().UTC()
	}
	ev := kafka.BillingSettlementEvent{
		RequestID:        in.RequestID,
		WalletID:         in.WalletID,
		WorkspaceID:      in.WorkspaceID,
		PriceVersionID:   in.Price.ID,
		InputTokens:      in.Usage.InputTokens,
		OutputTokens:     in.Usage.OutputTokens,
		CacheReadTokens:  in.Usage.CacheReadTokens,
		CacheWriteTokens: in.Usage.CacheWriteTokens,
		UsageSource:      string(in.UsageSource),
		HeldAmount:       in.HeldAmount.String(),
		Amount:           actual.String(),
		OccurredAt:       occurred,
	}

	if s.publisher != nil {
		s.publisher.ProduceBillingAsync(ctx, ev, func(payload []byte, prodErr error) {
			s.logger.Warn("kafka billing produce failed, spilling to local WAL",
				"request_id", in.RequestID,
				"wallet_id", in.WalletID,
				"error", prodErr,
			)
			if s.wal != nil && len(payload) > 0 {
				if walErr := s.wal.Append(in.WalletID, payload); walErr != nil {
					s.logger.Error("failed to append billing settlement to WAL",
						"request_id", in.RequestID,
						"wallet_id", in.WalletID,
						"error", walErr,
					)
				}
			}
		})
	}
	return actual
}

func (s *GatewayService) Release(ctx context.Context, workspaceID, requestID uuid.UUID) {
	if err := s.holds.ReleaseHold(ctx, workspaceID, requestID); err != nil {
		s.logger.ErrorContext(ctx, "failed to release redis hold",
			"request_id", requestID,
			"workspace_id", workspaceID,
			"error", err,
		)
	}
}
