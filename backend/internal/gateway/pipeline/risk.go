// Package pipeline executes the 8-stage goroutine-per-stream gateway forwarding pipeline.
package pipeline

import (
	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/archive"
	"github.com/MalteseMX/HyperLLM/backend/internal/protocol"
)

// RequestMeta describes the request identity and compliance posture for risk evaluation.
type RequestMeta struct {
	RequestID       uuid.UUID
	WorkspaceID     uuid.UUID
	ProjectID       uuid.UUID
	Model           string
	InboundProtocol protocol.Protocol
	ZDREnabled      bool
}

// RiskDetector evaluates pre-archive request bodies and post-stream responses for compliance tiering.
type RiskDetector interface {
	EvaluateRequest(reqMeta RequestMeta, rawBody []byte) (flagged bool)
	EvaluateResponse(reqMeta RequestMeta, resp *archive.ArchivedResponse) (flagged bool)
}

// NoopRiskDetector is the default risk detector returning false for both stages.
type NoopRiskDetector struct{}

func (NoopRiskDetector) EvaluateRequest(_ RequestMeta, _ []byte) bool {
	return false
}

func (NoopRiskDetector) EvaluateResponse(_ RequestMeta, _ *archive.ArchivedResponse) bool {
	return false
}

func retentionTier(zdrEnabled, riskFlagged bool) domain.RetentionTier {
	if !zdrEnabled {
		return domain.RetentionStandard
	}
	if riskFlagged {
		return domain.RetentionZDRFlagged
	}
	return domain.RetentionZDR
}
