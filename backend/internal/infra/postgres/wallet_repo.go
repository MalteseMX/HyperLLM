package postgres

import (
	"context"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
)

// WalletRepo provides PostgreSQL persistence over wallet, adjustment, and
// Kafka offset checkpoints.
type WalletRepo struct {
	tx *TxManager
}

func NewWalletRepo(tx *TxManager) *WalletRepo {
	return &WalletRepo{tx: tx}
}

func (r *WalletRepo) Create(ctx context.Context, q *sqlcdb.Queries, workspaceID uuid.UUID, currency string) (domain.Wallet, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	row, err := q.CreateWallet(ctx, sqlcdb.CreateWalletParams{
		WorkspaceID: workspaceID,
		Currency:    currency,
	})
	if err != nil {
		return domain.Wallet{}, MapError(err, "workspace not found", "wallet already exists for workspace")
	}
	return domain.Wallet{
		ID:          row.ID,
		WorkspaceID: row.WorkspaceID,
		Currency:    row.Currency,
		Status:      domain.WalletStatus(row.Status),
		Balance:     domain.Money(row.BalanceUnits),
		Version:     row.Version,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}

func (r *WalletRepo) GetByWorkspaceID(ctx context.Context, q *sqlcdb.Queries, workspaceID uuid.UUID) (domain.Wallet, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	row, err := q.GetWalletByWorkspaceID(ctx, workspaceID)
	if err != nil {
		return domain.Wallet{}, MapError(err, "wallet not found", "")
	}
	return domain.Wallet{
		ID:          row.ID,
		WorkspaceID: row.WorkspaceID,
		Currency:    row.Currency,
		Status:      domain.WalletStatus(row.Status),
		Balance:     domain.Money(row.BalanceUnits),
		Version:     row.Version,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}

func (r *WalletRepo) GetByWorkspaceIDForUpdate(ctx context.Context, q *sqlcdb.Queries, workspaceID uuid.UUID) (domain.Wallet, error) {
	row, err := q.GetWalletByWorkspaceIDForUpdate(ctx, workspaceID)
	if err != nil {
		return domain.Wallet{}, MapError(err, "wallet not found", "")
	}
	return domain.Wallet{
		ID:          row.ID,
		WorkspaceID: row.WorkspaceID,
		Currency:    row.Currency,
		Status:      domain.WalletStatus(row.Status),
		Balance:     domain.Money(row.BalanceUnits),
		Version:     row.Version,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}

func (r *WalletRepo) UpdateStatus(ctx context.Context, q *sqlcdb.Queries, workspaceID uuid.UUID, status domain.WalletStatus) (domain.Wallet, error) {
	row, err := q.UpdateWalletStatus(ctx, sqlcdb.UpdateWalletStatusParams{
		Status:      string(status),
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return domain.Wallet{}, MapError(err, "wallet not found", "")
	}
	return domain.Wallet{
		ID:          row.ID,
		WorkspaceID: row.WorkspaceID,
		Currency:    row.Currency,
		Status:      domain.WalletStatus(row.Status),
		Balance:     domain.Money(row.BalanceUnits),
		Version:     row.Version,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}

func (r *WalletRepo) ApplyDelta(ctx context.Context, q *sqlcdb.Queries, walletID uuid.UUID, delta domain.Money) (domain.Wallet, error) {
	row, err := q.ApplyWalletBalanceDelta(ctx, sqlcdb.ApplyWalletBalanceDeltaParams{
		DeltaUnits: int64(delta),
		WalletID:   walletID,
	})
	if err != nil {
		return domain.Wallet{}, MapError(err, "wallet not found", "")
	}
	return domain.Wallet{
		ID:          row.ID,
		WorkspaceID: row.WorkspaceID,
		Currency:    row.Currency,
		Status:      domain.WalletStatus(row.Status),
		Balance:     domain.Money(row.BalanceUnits),
		Version:     row.Version,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}

func (r *WalletRepo) InsertAdjustment(ctx context.Context, q *sqlcdb.Queries, adj domain.WalletAdjustment) (domain.WalletAdjustment, error) {
	row, err := q.InsertWalletAdjustment(ctx, sqlcdb.InsertWalletAdjustmentParams{
		WalletID:          adj.WalletID,
		WorkspaceID:       adj.WorkspaceID,
		ActorAdminID:      adj.ActorAdminID,
		IdempotencyKey:    adj.IdempotencyKey,
		Direction:         string(adj.Direction),
		AmountUnits:       int64(adj.Amount),
		BalanceAfterUnits: int64(adj.BalanceAfter),
		Reason:            adj.Reason,
	})
	if err != nil {
		return domain.WalletAdjustment{}, MapError(err, "wallet not found", "duplicate adjustment idempotency_key")
	}
	return domain.WalletAdjustment{
		ID:             row.ID,
		WalletID:       row.WalletID,
		WorkspaceID:    row.WorkspaceID,
		ActorAdminID:   row.ActorAdminID,
		IdempotencyKey: row.IdempotencyKey,
		Direction:      domain.AdjustmentDirection(row.Direction),
		Amount:         domain.Money(row.AmountUnits),
		BalanceAfter:   domain.Money(row.BalanceAfterUnits),
		Reason:         row.Reason,
		CreatedAt:      row.CreatedAt,
	}, nil
}

func (r *WalletRepo) GetAdjustmentByIdempotencyKey(ctx context.Context, q *sqlcdb.Queries, walletID uuid.UUID, key string) (domain.WalletAdjustment, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	row, err := q.GetWalletAdjustmentByIdempotencyKey(ctx, sqlcdb.GetWalletAdjustmentByIdempotencyKeyParams{
		WalletID:       walletID,
		IdempotencyKey: key,
	})
	if err != nil {
		return domain.WalletAdjustment{}, MapError(err, "wallet adjustment not found", "")
	}
	return domain.WalletAdjustment{
		ID:             row.ID,
		WalletID:       row.WalletID,
		WorkspaceID:    row.WorkspaceID,
		ActorAdminID:   row.ActorAdminID,
		IdempotencyKey: row.IdempotencyKey,
		Direction:      domain.AdjustmentDirection(row.Direction),
		Amount:         domain.Money(row.AmountUnits),
		BalanceAfter:   domain.Money(row.BalanceAfterUnits),
		Reason:         row.Reason,
		CreatedAt:      row.CreatedAt,
	}, nil
}

func (r *WalletRepo) ListAdjustments(ctx context.Context, workspaceID uuid.UUID, limit, offset int) ([]domain.WalletAdjustment, bool, error) {
	rows, err := r.tx.Queries().ListWalletAdjustments(ctx, sqlcdb.ListWalletAdjustmentsParams{
		WorkspaceID:  workspaceID,
		LimitPlusOne: int32(limit + 1),
		RowOffset:    int32(offset),
	})
	if err != nil {
		return nil, false, MapError(err, "workspace not found", "")
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	out := make([]domain.WalletAdjustment, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.WalletAdjustment{
			ID:             row.ID,
			WalletID:       row.WalletID,
			WorkspaceID:    row.WorkspaceID,
			ActorAdminID:   row.ActorAdminID,
			IdempotencyKey: row.IdempotencyKey,
			Direction:      domain.AdjustmentDirection(row.Direction),
			Amount:         domain.Money(row.AmountUnits),
			BalanceAfter:   domain.Money(row.BalanceAfterUnits),
			Reason:         row.Reason,
			CreatedAt:      row.CreatedAt,
		})
	}
	return out, hasMore, nil
}
