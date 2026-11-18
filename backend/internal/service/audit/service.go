package audit

import (
	"context"
	"encoding/json"
	"net/netip"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
)

// Store abstracts audit_log persistence.
type Store interface {
	Insert(ctx context.Context, q *sqlcdb.Queries, entry domain.AuditLog) (domain.AuditLog, error)
	ListByWorkspace(ctx context.Context, workspaceID uuid.UUID, limit, offset int) ([]domain.AuditLog, bool, error)
	ListByAdmin(ctx context.Context, adminID uuid.UUID, limit, offset int) ([]domain.AuditLog, bool, error)
	ListByUser(ctx context.Context, userID uuid.UUID, limit, offset int) ([]domain.AuditLog, bool, error)
	ListAll(ctx context.Context, limit, offset int) ([]domain.AuditLog, bool, error)
}

// Entry captures a single audit event before JSON serialization.
type Entry struct {
	WorkspaceID  *uuid.UUID
	ActorAdminID *uuid.UUID
	ActorUserID  *uuid.UUID
	Action       string
	ObjectType   string
	ObjectID     string
	Before       any
	After        any
	IP           *netip.Addr
}

// QueryFilter controls Admin audit log pagination and filtering.
type QueryFilter struct {
	WorkspaceID *uuid.UUID
	ActorType   string
	ActorID     *uuid.UUID
	Limit       int
	Offset      int
}

// Recorder records and queries audit logs.
type Recorder struct {
	store Store
}

func NewRecorder(store Store) *Recorder {
	return &Recorder{store: store}
}

// RecordTx writes an audit log entry inside an active transaction qtx (or standalone
// when qtx is nil).
func (r *Recorder) RecordTx(ctx context.Context, qtx *sqlcdb.Queries, e Entry) error {
	beforeJSON, err := marshalOptionalJSON(e.Before)
	if err != nil {
		return err
	}
	afterJSON, err := marshalOptionalJSON(e.After)
	if err != nil {
		return err
	}

	_, err = r.store.Insert(ctx, qtx, domain.AuditLog{
		WorkspaceID:  e.WorkspaceID,
		ActorAdminID: e.ActorAdminID,
		ActorUserID:  e.ActorUserID,
		Action:       e.Action,
		ObjectType:   e.ObjectType,
		ObjectID:     e.ObjectID,
		BeforeJSON:   beforeJSON,
		AfterJSON:    afterJSON,
		IP:           e.IP,
	})
	return err
}

// List returns paginated audit logs. Passing workspace_id together with actor filters
// returns domain.ErrUnprocessable (HTTP 422) per API contract.
func (r *Recorder) List(ctx context.Context, filter QueryFilter) ([]domain.AuditLog, bool, error) {
	hasWorkspace := filter.WorkspaceID != nil
	hasActor := filter.ActorType != "" || filter.ActorID != nil
	if hasWorkspace && hasActor {
		return nil, false, domain.NewError(domain.ErrUnprocessable, "workspace_id and actor filters are mutually exclusive")
	}

	limit := normalizeLimit(filter.Limit)
	offset := filter.Offset
	if offset < 0 {
		return nil, false, domain.NewError(domain.ErrValidation, "offset must be non-negative")
	}

	if hasWorkspace {
		return r.store.ListByWorkspace(ctx, *filter.WorkspaceID, limit, offset)
	}
	if hasActor {
		if filter.ActorID == nil || filter.ActorType == "" {
			return nil, false, domain.NewError(domain.ErrValidation, "actor_type and actor_id must both be provided")
		}
		switch filter.ActorType {
		case "admin":
			return r.store.ListByAdmin(ctx, *filter.ActorID, limit, offset)
		case "user":
			return r.store.ListByUser(ctx, *filter.ActorID, limit, offset)
		default:
			return nil, false, domain.NewError(domain.ErrValidation, "actor_type must be admin or user")
		}
	}

	return r.store.ListAll(ctx, limit, offset)
}

func normalizeLimit(limit int) int {
	if limit <= 0 {
		return 50
	}
	if limit > 200 {
		return 200
	}
	return limit
}

func marshalOptionalJSON(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	if raw, ok := v.([]byte); ok {
		return raw, nil
	}
	if raw, ok := v.(json.RawMessage); ok {
		return raw, nil
	}
	return json.Marshal(v)
}

var _ Store = (*postgres.AuditRepo)(nil)
