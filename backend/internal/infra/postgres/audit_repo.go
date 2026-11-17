package postgres

import (
	"context"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
)

// AuditRepo writes and queries immutable audit_log records.
type AuditRepo struct {
	tx *TxManager
}

func NewAuditRepo(tx *TxManager) *AuditRepo {
	return &AuditRepo{tx: tx}
}

func (r *AuditRepo) Insert(ctx context.Context, q *sqlcdb.Queries, entry domain.AuditLog) (domain.AuditLog, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	row, err := q.InsertAuditLog(ctx, sqlcdb.InsertAuditLogParams{
		WorkspaceID:  entry.WorkspaceID,
		ActorAdminID: entry.ActorAdminID,
		ActorUserID:  entry.ActorUserID,
		Action:       entry.Action,
		ObjectType:   entry.ObjectType,
		ObjectID:     entry.ObjectID,
		BeforeJson:   entry.BeforeJSON,
		AfterJson:    entry.AfterJSON,
		Ip:           entry.IP,
	})
	if err != nil {
		return domain.AuditLog{}, MapError(err, "", "")
	}
	return mapAuditLog(row), nil
}

func (r *AuditRepo) ListByWorkspace(ctx context.Context, workspaceID uuid.UUID, limit, offset int) ([]domain.AuditLog, bool, error) {
	rows, err := r.tx.Queries().ListAuditLogsByWorkspace(ctx, sqlcdb.ListAuditLogsByWorkspaceParams{
		WorkspaceID:  workspaceID,
		LimitPlusOne: int32(limit + 1),
		RowOffset:    int32(offset),
	})
	if err != nil {
		return nil, false, MapError(err, "", "")
	}
	return mapAuditPage(rows, limit), len(rows) > limit, nil
}

func (r *AuditRepo) ListByAdmin(ctx context.Context, adminID uuid.UUID, limit, offset int) ([]domain.AuditLog, bool, error) {
	rows, err := r.tx.Queries().ListAuditLogsByAdmin(ctx, sqlcdb.ListAuditLogsByAdminParams{
		ActorAdminID: adminID,
		LimitPlusOne: int32(limit + 1),
		RowOffset:    int32(offset),
	})
	if err != nil {
		return nil, false, MapError(err, "", "")
	}
	return mapAuditPage(rows, limit), len(rows) > limit, nil
}

func (r *AuditRepo) ListByUser(ctx context.Context, userID uuid.UUID, limit, offset int) ([]domain.AuditLog, bool, error) {
	rows, err := r.tx.Queries().ListAuditLogsByUser(ctx, sqlcdb.ListAuditLogsByUserParams{
		ActorUserID:  userID,
		LimitPlusOne: int32(limit + 1),
		RowOffset:    int32(offset),
	})
	if err != nil {
		return nil, false, MapError(err, "", "")
	}
	return mapAuditPage(rows, limit), len(rows) > limit, nil
}

func (r *AuditRepo) ListAll(ctx context.Context, limit, offset int) ([]domain.AuditLog, bool, error) {
	rows, err := r.tx.Queries().ListAuditLogs(ctx, sqlcdb.ListAuditLogsParams{
		LimitPlusOne: int32(limit + 1),
		RowOffset:    int32(offset),
	})
	if err != nil {
		return nil, false, MapError(err, "", "")
	}
	return mapAuditPage(rows, limit), len(rows) > limit, nil
}

func mapAuditPage(rows []sqlcdb.AuditLog, limit int) []domain.AuditLog {
	n := len(rows)
	if n > limit {
		n = limit
	}
	out := make([]domain.AuditLog, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, mapAuditLog(rows[i]))
	}
	return out
}

func mapAuditLog(row sqlcdb.AuditLog) domain.AuditLog {
	return domain.AuditLog{
		ID:           row.ID,
		WorkspaceID:  row.WorkspaceID,
		ActorAdminID: row.ActorAdminID,
		ActorUserID:  row.ActorUserID,
		Action:       row.Action,
		ObjectType:   row.ObjectType,
		ObjectID:     row.ObjectID,
		BeforeJSON:   row.BeforeJson,
		AfterJSON:    row.AfterJson,
		IP:           row.Ip,
		CreatedAt:    row.CreatedAt,
	}
}
