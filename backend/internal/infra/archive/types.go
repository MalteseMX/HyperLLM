package archive

import (
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
)

// TierPrefix maps a RetentionTier to its S3 object key prefix.
func TierPrefix(tier domain.RetentionTier) string {
	switch tier {
	case domain.RetentionZDR:
		return "zdr/"
	case domain.RetentionZDRFlagged:
		return "zdr-flagged/"
	default:
		return "standard/"
	}
}

// ArchivePointer locates an archived record inside a Zstd micro-block within an .seg file.
type ArchivePointer struct {
	Bucket       string
	Key          string
	Offset       int64
	Length       uint32
	RecordOffset uint32
	RecordLength uint32
}

// SameBlock reports whether two pointers reside in the exact same compressed micro-block.
func (p *ArchivePointer) SameBlock(other *ArchivePointer) bool {
	if p == nil || other == nil {
		return false
	}
	return p.Bucket == other.Bucket &&
		p.Key == other.Key &&
		p.Offset == other.Offset &&
		p.Length == other.Length
}

// ArchivedToolCall stores a reassembled assistant tool call.
type ArchivedToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// ArchivedResponse stores the reassembled assistant response metadata.
type ArchivedResponse struct {
	Text         string             `json:"text"`
	Thinking     string             `json:"thinking"`
	ToolCalls    []ArchivedToolCall `json:"tool_calls"`
	FinishReason string             `json:"finish_reason"`
	Truncated    bool               `json:"truncated"`
	Error        *string            `json:"error"`
}

// RequestArchivePayload is the archived metadata JSON serialized per request.
type RequestArchivePayload struct {
	RequestID          uuid.UUID        `json:"request_id"`
	InboundProtocol    string           `json:"inbound_protocol"`
	UpstreamProtocol   string           `json:"upstream_protocol"`
	Model              string           `json:"model"`
	RequestBody        *string          `json:"request_body"`
	RequestBodyExpired bool             `json:"request_body_expired"`
	Response           ArchivedResponse `json:"response"`
}

func sanitizeNodeID(nodeID string) string {
	trimmed := strings.TrimSpace(nodeID)
	if trimmed == "" {
		return "gateway-1"
	}
	var b strings.Builder
	b.Grow(len(trimmed))
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			b.WriteByte(c)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

// formatSpoolBase builds "{YYYY-MM-DD}__{sanitized_node}__{segment_uuid}".
func formatSpoolBase(ts time.Time, nodeID string, segID uuid.UUID) string {
	return fmt.Sprintf("%s__%s__%s", ts.UTC().Format("2006-01-02"), sanitizeNodeID(nodeID), segID.String())
}

// objectKeyFromSpoolFile reconstructs "{tier_prefix}dt={YYYY-MM-DD}/{node_id}-{segment_uuid}.seg"
// from a local spool filename ending in .part or .ready.
func objectKeyFromSpoolFile(tierPrefix, filename string) (string, error) {
	base := path.Base(strings.ReplaceAll(filename, "\\", "/"))
	base = strings.TrimSuffix(base, ".ready")
	base = strings.TrimSuffix(base, ".part")
	parts := strings.Split(base, "__")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return "", fmt.Errorf("invalid archive spool filename %q", filename)
	}
	return fmt.Sprintf("%sdt=%s/%s-%s.seg", tierPrefix, parts[0], parts[1], parts[2]), nil
}
