package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
)

// TxManager coordinates non-transactional reads and pgx.Tx-scoped writes over
// sqlc-generated queries.
type TxManager struct {
	pool    *pgxpool.Pool
	queries *sqlcdb.Queries
}

// NewTxManager constructs a TxManager backed by pool.
func NewTxManager(pool *pgxpool.Pool) *TxManager {
	return &TxManager{
		pool:    pool,
		queries: sqlcdb.New(pool),
	}
}

// Queries returns the pool-backed sqlc Queries handle for read operations or
// single-statement writes.
func (m *TxManager) Queries() *sqlcdb.Queries {
	return m.queries
}

// WithinTx executes fn inside a PostgreSQL transaction, committing on nil error
// and rolling back on any returned error or panic.
func (m *TxManager) WithinTx(ctx context.Context, fn func(qtx *sqlcdb.Queries) error) error {
	return pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		return fn(m.queries.WithTx(tx))
	})
}
