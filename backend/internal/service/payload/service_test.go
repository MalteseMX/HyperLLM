package payload

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/archive"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/clickhouse"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/audit"
)

type fakePointerStore struct {
	ptrs clickhouse.RequestLogPointers
}

func (f *fakePointerStore) GetRequestLogPointers(_ context.Context, _, _ uuid.UUID) (clickhouse.RequestLogPointers, error) {
	return f.ptrs, nil
}

type fakeArchiveReader struct {
	payload *archive.RequestArchivePayload
}

func (f *fakeArchiveReader) ReadPayload(_ context.Context, _, _ *archive.ArchivePointer) (*archive.RequestArchivePayload, error) {
	return f.payload, nil
}

type spyAuditStore struct {
	entries []domain.AuditLog
	failErr error
}

func (s *spyAuditStore) Insert(_ context.Context, _ *sqlcdb.Queries, entry domain.AuditLog) (domain.AuditLog, error) {
	if s.failErr != nil {
		return domain.AuditLog{}, s.failErr
	}
	s.entries = append(s.entries, entry)
	return entry, nil
}

func (s *spyAuditStore) ListByWorkspace(_ context.Context, _ uuid.UUID, _, _ int) ([]domain.AuditLog, bool, error) {
	return nil, false, nil
}

func (s *spyAuditStore) ListByAdmin(_ context.Context, _ uuid.UUID, _, _ int) ([]domain.AuditLog, bool, error) {
	return nil, false, nil
}

func (s *spyAuditStore) ListByUser(_ context.Context, _ uuid.UUID, _, _ int) ([]domain.AuditLog, bool, error) {
	return nil, false, nil
}

func (s *spyAuditStore) ListAll(_ context.Context, _, _ int) ([]domain.AuditLog, bool, error) {
	return nil, false, nil
}

func TestGetRequestPayloadEnforcesMandatoryAuditLog(t *testing.T) {
	wsID, reqID, adminID := uuid.New(), uuid.New(), uuid.New()
	bucket := "hyperllm-archive"
	key := "zdr-flagged/dt=2026-12-30/gw.seg"
	body := `{"model":"gpt-5"}`

	ptrs := clickhouse.RequestLogPointers{
		RequestID:     reqID,
		WorkspaceID:   wsID,
		RetentionTier: "zdr_flagged",
		ZDR:           true,
		RiskFlagged:   true,
		ArchiveBucket: &bucket,
		ArchiveKey:    &key,
		ArchiveLength: 100,
	}
	reader := &fakeArchiveReader{
		payload: &archive.RequestArchivePayload{
			RequestID:   reqID,
			RequestBody: &body,
			Response:    archive.ArchivedResponse{Text: "answer"},
		},
	}

	auditStore := &spyAuditStore{}
	svc := NewService(nil, &fakePointerStore{ptrs: ptrs}, reader, audit.NewRecorder(auditStore))

	got, err := svc.GetRequestPayload(context.Background(), adminID, nil, wsID, reqID)
	if err != nil {
		t.Fatalf("GetRequestPayload: %v", err)
	}
	if got.RequestBody == nil || *got.RequestBody != body || len(auditStore.entries) != 1 || auditStore.entries[0].Action != "view_payload" {
		t.Fatalf("unexpected payload or audit log: got=%+v audits=%+v", got, auditStore.entries)
	}

	// If audit write fails, payload MUST NOT be returned.
	failingAudit := &spyAuditStore{failErr: errors.New("audit write failed")}
	svcFail := NewService(nil, &fakePointerStore{ptrs: ptrs}, reader, audit.NewRecorder(failingAudit))
	if _, err := svcFail.GetRequestPayload(context.Background(), adminID, nil, wsID, reqID); err == nil {
		t.Fatal("expected error when mandatory view_payload audit fails")
	}
}
