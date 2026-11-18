package billing

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/audit"
)

// WalletCacheStore abstracts Redis wallet balance operations needed by control planes.
type WalletCacheStore interface {
	GetAvailable(ctx context.Context, workspaceID uuid.UUID) (domain.Money, bool, error)
	AdjustAvailable(ctx context.Context, workspaceID, adjustmentID uuid.UUID, signedDelta domain.Money) (bool, error)
	DeleteAvailable(ctx context.Context, workspaceID uuid.UUID) error
}

// AuthCacheInvalidator clears workspace API key caches when wallet status changes.
type AuthCacheInvalidator interface {
	Invalidate(ctx context.Context, keyHashes ...string) error
}

// Actor identifies the admin operator for wallet mutations.
type Actor struct {
	AdminID *uuid.UUID
	IP      *netip.Addr
}

// WalletService manages control-plane wallet lifecycle, reads, and PG-first adjustments.
type WalletService struct {
	tx        *postgres.TxManager
	wallets   *postgres.WalletRepo
	tenants   *postgres.TenantRepo
	audit     *audit.Recorder
	cache     WalletCacheStore
	authCache AuthCacheInvalidator
	logger    *slog.Logger
}

func NewWalletService(
	tx *postgres.TxManager,
	wallets *postgres.WalletRepo,
	tenants *postgres.TenantRepo,
	auditRec *audit.Recorder,
	cache WalletCacheStore,
	authCache AuthCacheInvalidator,
	logger *slog.Logger,
) *WalletService {
	if logger == nil {
		logger = slog.Default()
	}
	return &WalletService{
		tx:        tx,
		wallets:   wallets,
		tenants:   tenants,
		audit:     auditRec,
		cache:     cache,
		authCache: authCache,
		logger:    logger,
	}
}

func (s *WalletService) CreateWallet(ctx context.Context, actor Actor, workspaceID uuid.UUID, currency string) (domain.Wallet, error) {
	cur, err := domain.ValidateCurrency(currency)
	if err != nil {
		return domain.Wallet{}, err
	}

	var out domain.Wallet
	err = s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		if _, wErr := s.tenants.GetWorkspaceByID(ctx, qtx, workspaceID); wErr != nil {
			return wErr
		}
		created, cErr := s.wallets.Create(ctx, qtx, workspaceID, cur)
		if cErr != nil {
			return cErr
		}
		out = created
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			WorkspaceID:  &workspaceID,
			ActorAdminID: actor.AdminID,
			Action:       "create",
			ObjectType:   "wallet",
			ObjectID:     created.ID.String(),
			After:        walletAudit(created),
			IP:           actor.IP,
		})
	})
	return out, err
}

// GetWallet loads the wallet from PG and prefers Redis live available balance when present.
func (s *WalletService) GetWallet(ctx context.Context, workspaceID uuid.UUID) (domain.Wallet, error) {
	wallet, err := s.wallets.GetByWorkspaceID(ctx, nil, workspaceID)
	if err != nil {
		return domain.Wallet{}, err
	}
	if s.cache != nil {
		if avail, hit, cacheErr := s.cache.GetAvailable(ctx, workspaceID); cacheErr == nil && hit {
			wallet.Balance = avail
		}
	}
	return wallet, nil
}

func (s *WalletService) UpdateWalletStatus(ctx context.Context, actor Actor, workspaceID uuid.UUID, status domain.WalletStatus) (domain.Wallet, error) {
	if !status.Valid() {
		return domain.Wallet{}, domain.NewError(domain.ErrValidation, "invalid wallet status")
	}

	var out domain.Wallet
	var hashes []string
	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		before, err := s.wallets.GetByWorkspaceIDForUpdate(ctx, qtx, workspaceID)
		if err != nil {
			return err
		}
		updated, err := s.wallets.UpdateStatus(ctx, qtx, workspaceID, status)
		if err != nil {
			return err
		}
		if before.Status != updated.Status {
			h, hErr := s.tenants.ListActiveAPIKeyHashesByWorkspaceID(ctx, qtx, workspaceID)
			if hErr != nil {
				return hErr
			}
			hashes = h
		}
		out = updated
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			WorkspaceID:  &workspaceID,
			ActorAdminID: actor.AdminID,
			Action:       "update",
			ObjectType:   "wallet",
			ObjectID:     updated.ID.String(),
			Before:       walletAudit(before),
			After:        walletAudit(updated),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.Wallet{}, err
	}
	if s.authCache != nil && len(hashes) > 0 {
		if invErr := s.authCache.Invalidate(ctx, hashes...); invErr != nil {
			s.logger.WarnContext(ctx, "failed to invalidate auth cache on wallet status change", "workspace_id", workspaceID, "error", invErr)
		}
	}
	return out, nil
}

func (s *WalletService) ListAdjustments(ctx context.Context, workspaceID uuid.UUID, limit, offset int) ([]domain.WalletAdjustment, bool, error) {
	if offset < 0 {
		return nil, false, domain.NewError(domain.ErrValidation, "offset must be non-negative")
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if _, err := s.wallets.GetByWorkspaceID(ctx, nil, workspaceID); err != nil {
		return nil, false, err
	}
	return s.wallets.ListAdjustments(ctx, workspaceID, limit, offset)
}

type AdjustWalletInput struct {
	Direction      domain.AdjustmentDirection
	Amount         string
	IdempotencyKey *string
	Reason         *string
}

// AdjustWallet commits the PostgreSQL ledger and balance update first, then
// synchronizes Redis available balance via idempotent Lua with 3 retries and
// key-deletion fallback.
func (s *WalletService) AdjustWallet(ctx context.Context, actor Actor, workspaceID uuid.UUID, in AdjustWalletInput) (domain.WalletAdjustment, error) {
	if !in.Direction.Valid() {
		return domain.WalletAdjustment{}, domain.NewError(domain.ErrValidation, "direction must be credit or debit")
	}
	amount, err := domain.ParseMoney(in.Amount)
	if err != nil {
		return domain.WalletAdjustment{}, err
	}
	if amount <= 0 {
		return domain.WalletAdjustment{}, domain.NewError(domain.ErrValidation, "amount must be positive")
	}

	signedDelta := amount
	if in.Direction == domain.AdjustmentDebit {
		signedDelta = -amount
	}

	var idemKey *string
	if in.IdempotencyKey != nil {
		if trimmed := strings.TrimSpace(*in.IdempotencyKey); trimmed != "" {
			idemKey = &trimmed
		}
	}

	var out domain.WalletAdjustment
	var duplicateHit bool

	err = s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		before, err := s.wallets.GetByWorkspaceIDForUpdate(ctx, qtx, workspaceID)
		if err != nil {
			return err
		}

		if idemKey != nil {
			existing, getErr := s.wallets.GetAdjustmentByIdempotencyKey(ctx, qtx, before.ID, *idemKey)
			if getErr == nil {
				out = existing
				duplicateHit = true
				return nil
			}
			if !errors.Is(getErr, domain.ErrNotFound) {
				return getErr
			}
		}

		after, err := s.wallets.ApplyDelta(ctx, qtx, before.ID, signedDelta)
		if err != nil {
			return err
		}
		adj, err := s.wallets.InsertAdjustment(ctx, qtx, domain.WalletAdjustment{
			WalletID:       before.ID,
			WorkspaceID:    workspaceID,
			ActorAdminID:   actor.AdminID,
			IdempotencyKey: idemKey,
			Direction:      in.Direction,
			Amount:         amount,
			BalanceAfter:   after.Balance,
			Reason:         in.Reason,
		})
		if err != nil {
			return err
		}
		out = adj

		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			WorkspaceID:  &workspaceID,
			ActorAdminID: actor.AdminID,
			Action:       "adjust",
			ObjectType:   "wallet",
			ObjectID:     before.ID.String(),
			Before:       walletAudit(before),
			After: map[string]any{
				"balance":       after.Balance.String(),
				"version":       after.Version,
				"adjustment_id": adj.ID,
				"direction":     adj.Direction,
				"amount":        adj.Amount.String(),
			},
			IP: actor.IP,
		})
	})
	if err != nil {
		return domain.WalletAdjustment{}, err
	}

	if !duplicateHit && s.cache != nil {
		s.syncRedisAfterAdjustment(ctx, workspaceID, out.ID, signedDelta)
	}
	return out, nil
}

func (s *WalletService) syncRedisAfterAdjustment(ctx context.Context, workspaceID, adjID uuid.UUID, signedDelta domain.Money) {
	var lastErr error
retryLoop:
	for attempt := 0; attempt < 3; attempt++ {
		if _, err := s.cache.AdjustAvailable(ctx, workspaceID, adjID, signedDelta); err == nil {
			return
		} else {
			lastErr = err
		}
		select {
		case <-ctx.Done():
			break retryLoop
		case <-time.After(time.Duration(attempt+1) * 50 * time.Millisecond):
		}
	}

	s.logger.ErrorContext(ctx, "failed to sync redis balance after pg wallet adjustment, invalidating cache key",
		"workspace_id", workspaceID,
		"adjustment_id", adjID,
		"error", lastErr,
	)
	if delErr := s.cache.DeleteAvailable(ctx, workspaceID); delErr != nil {
		s.logger.ErrorContext(ctx, "failed to delete stale redis wallet balance key",
			"workspace_id", workspaceID,
			"error", delErr,
		)
	}
}

func walletAudit(w domain.Wallet) map[string]any {
	return map[string]any{
		"id":           w.ID,
		"workspace_id": w.WorkspaceID,
		"currency":     w.Currency,
		"status":       w.Status,
		"balance":      w.Balance.String(),
		"version":      w.Version,
	}
}
