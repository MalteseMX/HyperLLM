package payload

import (
	"context"
	"net/netip"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/archive"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/clickhouse"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/audit"
)

// PointerStore retrieves archived request/response pointers from ClickHouse.
type PointerStore interface {
	GetRequestLogPointers(ctx context.Context, workspaceID, requestID uuid.UUID) (clickhouse.RequestLogPointers, error)
}

// ArchiveReader retrieves and decompresses archived payloads via Byte-Range S3 reads.
type ArchiveReader interface {
	ReadPayload(ctx context.Context, reqPtr, metaPtr *archive.ArchivePointer) (*archive.RequestArchivePayload, error)
}

// Service implements Admin-only request/response payload inspection with
// mandatory view_payload audit logging.
type Service struct {
	tenants *postgres.TenantRepo
	ch      PointerStore
	reader  ArchiveReader
	audit   *audit.Recorder
}

func NewService(tenants *postgres.TenantRepo, ch PointerStore, reader ArchiveReader, auditRec *audit.Recorder) *Service {
	return &Service{
		tenants: tenants,
		ch:      ch,
		reader:  reader,
		audit:   auditRec,
	}
}

func (s *Service) GetRequestPayload(
	ctx context.Context,
	actorAdminID uuid.UUID,
	actorIP *netip.Addr,
	workspaceID, requestID uuid.UUID,
) (*archive.RequestArchivePayload, error) {
	if s.tenants != nil {
		if _, err := s.tenants.GetWorkspaceByID(ctx, nil, workspaceID); err != nil {
			return nil, err
		}
	}
	if s.ch == nil || s.reader == nil {
		return nil, domain.NewError(domain.ErrServiceUnavailable, "archive inspection is unavailable")
	}

	ptrs, err := s.ch.GetRequestLogPointers(ctx, workspaceID, requestID)
	if err != nil {
		return nil, err
	}

	if ptrs.ArchiveBucket == nil || *ptrs.ArchiveBucket == "" || ptrs.ArchiveKey == nil || *ptrs.ArchiveKey == "" || ptrs.ArchiveLength == 0 {
		return nil, domain.NewError(domain.ErrNotFound, "archived payload not available for this request")
	}

	bucket := *ptrs.ArchiveBucket
	metaPtr := &archive.ArchivePointer{
		Bucket:       bucket,
		Key:          *ptrs.ArchiveKey,
		Offset:       int64(ptrs.ArchiveOffset),
		Length:       ptrs.ArchiveLength,
		RecordOffset: ptrs.ArchiveRecordOffset,
		RecordLength: ptrs.ArchiveRecordLength,
	}

	var reqPtr *archive.ArchivePointer
	if ptrs.RequestArchiveKey != nil && *ptrs.RequestArchiveKey != "" && ptrs.RequestArchiveLength > 0 {
		reqPtr = &archive.ArchivePointer{
			Bucket:       bucket,
			Key:          *ptrs.RequestArchiveKey,
			Offset:       int64(ptrs.RequestArchiveOffset),
			Length:       ptrs.RequestArchiveLength,
			RecordOffset: ptrs.RequestArchiveRecordOffset,
			RecordLength: ptrs.RequestArchiveRecordLength,
		}
	}

	payload, err := s.reader.ReadPayload(ctx, reqPtr, metaPtr)
	if err != nil {
		return nil, err
	}

	if err := s.audit.RecordTx(ctx, nil, audit.Entry{
		WorkspaceID:  &workspaceID,
		ActorAdminID: &actorAdminID,
		Action:       "view_payload",
		ObjectType:   "request_log",
		ObjectID:     requestID.String(),
		After: map[string]any{
			"retention_tier":       ptrs.RetentionTier,
			"zdr":                  ptrs.ZDR,
			"risk_flagged":         ptrs.RiskFlagged,
			"request_body_expired": payload.RequestBodyExpired,
		},
		IP: actorIP,
	}); err != nil {
		return nil, err
	}

	return payload, nil
}
