package audit

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
)

type fakeAuditStore struct {
	inserted []domain.AuditLog
}

func (f *fakeAuditStore) Insert(_ context.Context, _ *sqlcdb.Queries, entry domain.AuditLog) (domain.AuditLog, error) {
	f.inserted = append(f.inserted, entry)
	return entry, nil
}

func (f *fakeAuditStore) ListByWorkspace(_ context.Context, _ uuid.UUID, _, _ int) ([]domain.AuditLog, bool, error) {
	return f.inserted, false, nil
}

func (f *fakeAuditStore) ListByAdmin(_ context.Context, _ uuid.UUID, _, _ int) ([]domain.AuditLog, bool, error) {
	return f.inserted, false, nil
}

func (f *fakeAuditStore) ListByUser(_ context.Context, _ uuid.UUID, _, _ int) ([]domain.AuditLog, bool, error) {
	return f.inserted, false, nil
}

func (f *fakeAuditStore) ListAll(_ context.Context, _, _ int) ([]domain.AuditLog, bool, error) {
	return f.inserted, false, nil
}

func TestRecorderListMutualExclusionAndRecordTx(t *testing.T) {
	store := &fakeAuditStore{}
	rec := NewRecorder(store)

	wsID := uuid.New()
	adminID := uuid.New()
	err := rec.RecordTx(context.Background(), nil, Entry{
		WorkspaceID:  &wsID,
		ActorAdminID: &adminID,
		Action:       "create",
		ObjectType:   "workspace",
		ObjectID:     wsID.String(),
		After:        map[string]any{"name": "demo"},
	})
	if err != nil {
		t.Fatalf("RecordTx: %v", err)
	}
	if len(store.inserted) != 1 || string(store.inserted[0].AfterJSON) != `{"name":"demo"}` {
		t.Fatalf("unexpected inserted entry: %+v", store.inserted)
	}

	if _, _, err := rec.List(context.Background(), QueryFilter{
		WorkspaceID: &wsID,
		ActorType:   "admin",
		ActorID:     &adminID,
	}); !errors.Is(err, domain.ErrUnprocessable) {
		t.Fatalf("expected ErrUnprocessable for mutually exclusive filters, got %v", err)
	}

	if _, _, err := rec.List(context.Background(), QueryFilter{
		ActorType: "robot",
		ActorID:   &adminID,
	}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for invalid actor_type, got %v", err)
	}
}
