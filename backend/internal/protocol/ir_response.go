package protocol

type FinishReason string

const (
	FinishStop          FinishReason = "stop"
	FinishLength        FinishReason = "length"
	FinishToolCalls     FinishReason = "tool_calls"
	FinishContentFilter FinishReason = "content_filter"
	FinishError         FinishReason = "error"
)

type Response struct {
	ID                               string
	Model                            string
	Message                          Message
	FinishReason                     FinishReason
	Error                            *ErrorEnvelope
	Usage                            *Usage
	AnthropicStopReason              string
	AnthropicStopSequence            *string
	AnthropicStopDetails             []byte
	OpenAIResponsesIncompleteDetails []byte
}

type ErrorEnvelope struct {
	StatusCode       int
	Type             string
	Code             string
	Message          string
	Param            string
	Misalignment     []byte // OpenAI error object extension, preserved as validated JSON.
	AnthropicDetails []byte // Anthropic error.details, preserved as validated JSON.
	RequestID        string // Anthropic top-level request_id when supplied in the body.
}

// StreamWriteContext holds lightweight metadata needed during long-lived SSE emission
// so the inbound request slice and full Request object can be GC'd after 200 headers arrive.
type StreamWriteContext struct {
	Model        string
	IncludeUsage bool
}

type StreamEventKind uint8

const (
	EventResponseStart StreamEventKind = iota + 1
	EventMessageStart
	EventContentBlockStart
	EventContentBlockDelta
	EventCitationsDelta
	EventResponsesAnnotation
	EventContentBlockStop
	EventToolInputDelta
	EventThinkingSignatureDelta
	EventThinkingBlockCompleted
	EventUsage
	EventResponseCompleted
	EventError
)

type StreamEvent struct {
	Kind                             StreamEventKind
	ResponseID                       string
	Model                            string
	BlockIndex                       int
	BlockType                        ContentType
	TextDelta                        string
	ToolCallID                       string
	ToolName                         string
	ToolArgsJSON                     string
	Thinking                         string
	Signature                        string
	Citation                         []byte
	Annotation                       []byte
	AnnotationIndex                  int
	Replay                           ThinkingReplay
	FinishReason                     FinishReason
	AnthropicStopReason              string
	AnthropicStopSequence            *string
	AnthropicStopDetails             []byte
	OpenAIResponsesIncompleteDetails []byte
	OpenAIResponsesPhase             string
	// OpenToolCallBlock preserves a trailing Anthropic tool_use block without content_block_stop.
	OpenToolCallBlock bool
	Usage             *Usage
	Error             *ErrorEnvelope
}

// StreamEventValidator enforces per-stream protocol invariants:
// at most one EventUsage and strict terminal event semantics.
