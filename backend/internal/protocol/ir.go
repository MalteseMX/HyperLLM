package protocol

import (
	"fmt"
	"strings"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

type RawText = jsonx.RawText

func RawTextFromValidatedSlice(escapedInner []byte) RawText {
	return jsonx.RawTextFromValidatedSlice(escapedInner)
}

func RawTextFromString(s string) RawText {
	return jsonx.RawTextFromString(s)
}

type Role uint8

const (
	RoleSystem Role = iota + 1
	RoleDeveloper
	RoleUser
	RoleAssistant
	RoleTool
)

type ContentType uint8

const (
	ContentText ContentType = iota + 1
	ContentImage
	ContentFile
	ContentToolCall
	ContentToolResult
	ContentThinking
	ContentRefusal
)

type MediaKind uint8

const (
	MediaURL MediaKind = iota + 1
	MediaBase64
)

type MediaSource struct {
	Kind     MediaKind
	URL      string
	MIMEType string
	Data     string
}

// ThinkingSource isolates provider-specific reasoning replay structures.
type ThinkingSource uint8

const (
	ThinkingSourceNone ThinkingSource = iota
	ThinkingSourceAnthropic
	ThinkingSourceOpenAIResponses
)

// ThinkingReplay stores opaque provider-specific verification metadata for reasoning replay.
type ThinkingReplay struct {
	Source           ThinkingSource
	Signature        string   // Anthropic
	ID               string   // OpenAI Responses reasoning item id
	Summary          []string // OpenAI Responses summary text segments
	Content          []string // OpenAI Responses raw reasoning content (nil = omitted)
	EncryptedContent string   // OpenAI Responses encrypted replay token
	Status           string   // "", "in_progress", "completed", "incomplete"
	Redacted         bool     // Anthropic opaque redacted_thinking block
	RedactedData     string   // Opaque Anthropic replay value, pass through unchanged
}

// ContentBlock uses a flat tagged struct to minimize heap boxing allocations on hot paths.
type ContentBlock struct {
	Type                       ContentType
	Text                       RawText        // ContentText, ContentRefusal
	Media                      MediaSource    // ContentImage, ContentFile
	Detail                     string         // ContentImage ("auto"/"low"/"high")
	Filename                   string         // ContentFile
	ToolCallID                 string         // ContentToolCall, ContentToolResult
	ToolName                   string         // ContentToolCall
	Arguments                  []byte         // ContentToolCall argument string bytes, object-validated for Anthropic input
	SubBlocks                  []ContentBlock // ContentToolResult (TEXT / IMAGE / FILE only)
	IsError                    bool           // ContentToolResult
	Thinking                   string         // ContentThinking human-readable text
	Replay                     ThinkingReplay // ContentThinking replay metadata
	AnthropicCacheControl      []byte         // Optional Anthropic content-block cache breakpoint
	AnthropicCitations         []byte         // Optional Anthropic text-block citation array
	OpenAIResponsesAnnotations []byte         // Optional OpenAI Responses output-text annotation array
	OpenAIResponsesPhase       string         // Optional Responses assistant message phase.
}

type Message struct {
	Role    Role
	Content []ContentBlock
	// OpenAIResponsesPhase labels assistant output history as commentary or final_answer.
	// It is preserved only by the OpenAI Responses protocol.
	OpenAIResponsesPhase string
}

// NewMessage enforces canonical message composition invariants:
// - RoleTool must be non-empty and contain only ContentToolResult blocks.
// - RoleUser may have zero or more ContentToolResult blocks BEFORE normal blocks, never after.
// - No other role may contain ContentToolResult blocks.
func NewMessage(role Role, content []ContentBlock) (Message, error) {
	switch role {
	case RoleTool:
		if len(content) == 0 {
			return Message{}, NewInvalidRequestError("tool message must not be empty", "messages")
		}
		for _, b := range content {
			if b.Type != ContentToolResult {
				return Message{}, NewInvalidRequestError("tool message may only contain tool_result blocks", "messages")
			}
			if err := validateToolResultSubBlocks(b); err != nil {
				return Message{}, err
			}
		}
	case RoleUser:
		seenNormal := false
		for _, b := range content {
			if b.Type == ContentToolResult {
				if seenNormal {
					return Message{}, NewInvalidRequestError("user message must not place tool_result after normal content blocks", "messages")
				}
				if err := validateToolResultSubBlocks(b); err != nil {
					return Message{}, err
				}
			} else {
				seenNormal = true
			}
		}
	case RoleSystem, RoleDeveloper, RoleAssistant:
		for _, b := range content {
			if b.Type == ContentToolResult {
				return Message{}, NewInvalidRequestError("non-user/non-tool message must not contain tool_result", "messages")
			}
		}
	default:
		return Message{}, NewInvalidRequestError("invalid message role", "messages")
	}

	return Message{Role: role, Content: content}, nil
}

func validateToolResultSubBlocks(b ContentBlock) error {
	for _, sub := range b.SubBlocks {
		switch sub.Type {
		case ContentText, ContentImage, ContentFile:
		default:
			return NewInvalidRequestError("tool_result sub-blocks may only contain text, image, or file", "tool_result")
		}
	}
	return nil
}

type ToolType uint8

const (
	ToolFunction ToolType = iota + 1
	ToolWebSearch
	ToolFileSearch
	ToolComputerUse
	ToolCodeInterpreter
)

type Tool struct {
	Type             ToolType
	Name             string
	Description      string
	Parameters       []byte // Validated JSON object bytes for ToolFunction
	Strict           *bool
	AnthropicOptions *AnthropicToolOptions
	RawConfig        []byte // Optional raw JSON payload for hosted built-in tools
}

type AnthropicToolOptions struct {
	CacheControl        []byte
	InputExamples       []byte
	EagerInputStreaming []byte
}

type ToolChoiceMode uint8

const (
	ToolChoiceUnset ToolChoiceMode = iota
	ToolChoiceAuto
	ToolChoiceNone
	ToolChoiceRequired
	ToolChoiceTool
)

type ToolChoice struct {
	Mode ToolChoiceMode
	Name string
}

type AnthropicRequestOptions struct {
	CacheControl []byte
	Thinking     []byte
	Metadata     []byte
	OutputConfig []byte
}

type OpenAIResponsesRequestOptions struct {
	Include              []byte
	Reasoning            []byte
	Text                 []byte
	ServiceTier          []byte
	PromptCacheKey       []byte
	PromptCacheOptions   []byte
	ClientMetadata       []byte
	StreamOptions        []byte
	Metadata             []byte
	SafetyIdentifier     []byte
	PromptCacheRetention []byte
	Truncation           []byte
}

type State struct {
	PreviousResponseID string
	Store              *bool
	Background         *bool
}

type Request struct {
	Model                  string
	Messages               []Message
	Instructions           *string // nil = omitted; non-nil preserves explicit empty string ""
	Stream                 bool
	IncludeUsage           bool
	MaxTokens              *int
	Temperature            *float64
	TopP                   *float64
	Stop                   []string
	Tools                  []Tool
	ToolChoice             ToolChoice
	ParallelToolCalls      *bool
	AnthropicOptions       *AnthropicRequestOptions
	OpenAIResponsesOptions *OpenAIResponsesRequestOptions
	State                  State
}

// MessagesWithInstructions projects Request.Instructions to a leading RoleSystem
// message when converting to stateless targets (openai_chat, anthropic_messages).
func (r *Request) MessagesWithInstructions() ([]Message, error) {
	if r.Instructions != nil && r.State.PreviousResponseID != "" {
		return nil, NewInvalidRequestError("instructions cannot be combined with previous_response_id on stateless target protocol", "instructions")
	}
	if r.Instructions == nil {
		return r.Messages, nil
	}
	out := make([]Message, 0, len(r.Messages)+1)
	out = append(out, Message{
		Role: RoleSystem,
		Content: []ContentBlock{{
			Type: ContentText,
			Text: RawTextFromString(*r.Instructions),
		}},
	})
	out = append(out, r.Messages...)
	return out, nil
}

// GroupToolTurns coalesces adjacent RoleAssistant messages and folds contiguous RoleTool
// results (plus one immediately following pure non-tool-result RoleUser message) into
// unified Anthropic-style alternating User/Assistant turns without crossing boundaries.
func GroupToolTurns(msgs []Message) []Message {
	if len(msgs) == 0 {
		return nil
	}
	out := make([]Message, 0, len(msgs))
	for i := 0; i < len(msgs); i++ {
		m := msgs[i]
		if m.Role == RoleAssistant {
			if len(out) > 0 && out[len(out)-1].Role == RoleAssistant {
				combined := make([]ContentBlock, 0, len(out[len(out)-1].Content)+len(m.Content))
				combined = append(combined, out[len(out)-1].Content...)
				combined = append(combined, m.Content...)
				out[len(out)-1].Content = combined
				continue
			}
			out = append(out, m)
			continue
		}

		if m.Role == RoleTool {
			blocks := make([]ContentBlock, 0, len(m.Content))
			blocks = append(blocks, m.Content...)
			j := i + 1
			for j < len(msgs) && msgs[j].Role == RoleTool {
				blocks = append(blocks, msgs[j].Content...)
				j++
			}
			if j < len(msgs) && msgs[j].Role == RoleUser && !hasToolResultBlock(msgs[j]) {
				blocks = append(blocks, msgs[j].Content...)
				j++
			}
			out = append(out, Message{Role: RoleUser, Content: blocks})
			i = j - 1
			continue
		}

		out = append(out, m)
	}
	return out
}

func hasToolResultBlock(m Message) bool {
	for _, b := range m.Content {
		if b.Type == ContentToolResult {
			return true
		}
	}
	return false
}

// SplitToolResults expands a RoleTool (with multiple results) or mixed RoleUser message
// into single-result RoleTool messages followed by any trailing normal RoleUser blocks.
func SplitToolResults(msg Message) []Message {
	if msg.Role != RoleTool && msg.Role != RoleUser {
		return []Message{msg}
	}
	var out []Message
	var trailing []ContentBlock
	for _, b := range msg.Content {
		if b.Type == ContentToolResult {
			out = append(out, Message{
				Role:    RoleTool,
				Content: []ContentBlock{b},
			})
		} else {
			trailing = append(trailing, b)
		}
	}
	if len(trailing) > 0 {
		out = append(out, Message{
			Role:    RoleUser,
			Content: trailing,
		})
	}
	if len(out) == 0 {
		return []Message{msg}
	}
	return out
}

// ResponsesOutputItem models one top-level item in OpenAI Responses output arrays,
// preserving interleaved text/refusal/reasoning/tool-call order identically for sync and stream writers.
type ResponsesOutputItemKind uint8

const (
	ResponsesItemReasoning ResponsesOutputItemKind = iota + 1
	ResponsesItemMessage
	ResponsesItemFunctionCall
)

type ResponsesOutputItem struct {
	OutputIndex int
	Kind        ResponsesOutputItemKind
	ItemID      string
	Phase       string         // OpenAI Responses assistant message phase, when supplied.
	Parts       []ContentBlock // For message: Text/Refusal parts in exact order
	Block       ContentBlock   // For reasoning or function_call
}

// ProjectResponsesOutputItems partitions assistant ContentBlocks into ordered OpenAI Responses
// top-level items using deterministic sequential IDs seeded with idPrefix.
func ProjectResponsesOutputItems(blocks []ContentBlock, idPrefix string) []ResponsesOutputItem {
	var items []ResponsesOutputItem
	openMsgIdx := -1
	seq := 0
	nextID := func(prefix string) string {
		seq++
		if idPrefix != "" {
			return fmt.Sprintf("%s%s_%d", prefix, idPrefix, seq)
		}
		return fmt.Sprintf("%s%d", prefix, seq)
	}

	for _, b := range blocks {
		switch b.Type {
		case ContentText, ContentRefusal:
			phase := b.OpenAIResponsesPhase
			if openMsgIdx < 0 || items[openMsgIdx].Phase != phase {
				openMsgIdx = len(items)
				items = append(items, ResponsesOutputItem{
					OutputIndex: len(items),
					Kind:        ResponsesItemMessage,
					ItemID:      nextID("msg_"),
					Phase:       phase,
					Parts:       []ContentBlock{b},
				})
			} else {
				items[openMsgIdx].Parts = append(items[openMsgIdx].Parts, b)
			}
		case ContentThinking:
			openMsgIdx = -1
			itemID := b.Replay.ID
			if itemID == "" {
				itemID = nextID("rs_")
			}
			items = append(items, ResponsesOutputItem{
				OutputIndex: len(items),
				Kind:        ResponsesItemReasoning,
				ItemID:      itemID,
				Block:       b,
			})
		case ContentToolCall:
			openMsgIdx = -1
			itemID := b.ToolCallID
			if itemID == "" {
				itemID = nextID("fc_")
			}
			items = append(items, ResponsesOutputItem{
				OutputIndex: len(items),
				Kind:        ResponsesItemFunctionCall,
				ItemID:      itemID,
				Block:       b,
			})
		}
	}
	return items
}

// Usage stores non-overlapping billing token buckets:
// InputTokens excludes CacheReadTokens and CacheWriteTokens;
// OutputTokens includes reasoning tokens (ReasoningTokens is informational only).
type CacheWriteBreakdown struct {
	Protocol       Protocol
	ShortTTLTokens uint64
	LongTTLTokens  uint64
}

type Usage struct {
	InputTokens         uint64
	OutputTokens        uint64
	CacheReadTokens     uint64
	CacheWriteTokens    uint64
	ReasoningTokens     uint64
	CacheWriteBreakdown *CacheWriteBreakdown
}

// NormalizeOpenAIUsage converts OpenAI inclusive input/prompt counters into
// non-overlapping canonical buckets.
func NormalizeOpenAIUsage(promptOrInputTokens, outputTokens, cachedTokens, cacheWriteTokens, reasoningTokens uint64) Usage {
	uncached := uint64(0)
	cacheTokens := cachedTokens
	if cacheWriteTokens > ^uint64(0)-cacheTokens {
		cacheTokens = ^uint64(0)
	} else {
		cacheTokens += cacheWriteTokens
	}
	if promptOrInputTokens > cacheTokens {
		uncached = promptOrInputTokens - cacheTokens
	}
	return Usage{
		InputTokens:      uncached,
		OutputTokens:     outputTokens,
		CacheReadTokens:  cachedTokens,
		CacheWriteTokens: cacheWriteTokens,
		ReasoningTokens:  reasoningTokens,
	}
}

func readUsageTokenCount(cur *jsonx.Cursor, field string) (uint64, error) {
	value, err := cur.ReadInt64()
	if err != nil {
		return 0, err
	}
	if value < 0 {
		return 0, NewProtocolViolationError(field + " must be non-negative")
	}
	return uint64(value), nil
}

func decodeCacheWriteBreakdown(cur *jsonx.Cursor, protocol Protocol, shortField, longField string) (*CacheWriteBreakdown, error) {
	if cur.TryConsumeNull() {
		return nil, nil
	}
	var details CacheWriteBreakdown
	var seen uint8
	err := cur.ReadObject(func(key []byte) error {
		field := string(key)
		switch field {
		case shortField:
			value, err := readUsageTokenCount(cur, "usage."+field)
			if err == nil {
				details.ShortTTLTokens = value
				seen |= 1
			}
			return err
		case longField:
			value, err := readUsageTokenCount(cur, "usage."+field)
			if err == nil {
				details.LongTTLTokens = value
				seen |= 2
			}
			return err
		default:
			return cur.SkipValue()
		}
	})
	if err != nil {
		return nil, err
	}
	if seen != 3 {
		return nil, NewProtocolViolationError("cache write breakdown is missing a retention bucket")
	}
	details.Protocol = protocol
	return &details, nil
}

func cacheWriteBreakdownTotal(details *CacheWriteBreakdown) (uint64, error) {
	if details == nil {
		return 0, nil
	}
	if details.ShortTTLTokens > ^uint64(0)-details.LongTTLTokens {
		return 0, NewProtocolViolationError("cache write breakdown overflows")
	}
	return details.ShortTTLTokens + details.LongTTLTokens, nil
}

func validateCacheWriteBreakdown(target Protocol, usage *Usage) error {
	if usage == nil || usage.CacheWriteBreakdown == nil {
		return nil
	}
	details := usage.CacheWriteBreakdown
	if details.Protocol != ProtocolAnthropicMessages && details.Protocol != ProtocolOpenAIResponses {
		return NewInvalidRequestError("invalid cache write breakdown protocol", "usage")
	}
	total, err := cacheWriteBreakdownTotal(details)
	if err != nil {
		return NewInvalidRequestError("cache write breakdown overflows", "usage")
	}
	if total != usage.CacheWriteTokens {
		return NewInvalidRequestError("cache write breakdown does not match cache_write_tokens", "usage")
	}
	if details.Protocol == target || total == 0 {
		return nil
	}
	return NewUnsupportedCapabilityError("cache write retention details cannot be represented in the target protocol")
}

// OpenAIPromptTotal reconstructs inclusive prompt_tokens/input_tokens from canonical non-overlapping buckets.
func (u Usage) OpenAIPromptTotal() uint64 {
	return u.InputTokens + u.CacheReadTokens + u.CacheWriteTokens
}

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
type StreamEventValidator struct {
	usageCount int
	terminal   bool
}

func (v *StreamEventValidator) Accept(ev StreamEvent) error {
	if v.terminal {
		return NewProtocolViolationError("upstream emitted stream event after terminal event")
	}
	switch ev.Kind {
	case EventUsage:
		v.usageCount++
		if v.usageCount > 1 {
			return NewProtocolViolationError("upstream emitted multiple usage events in single stream")
		}
	case EventResponseCompleted, EventError:
		v.terminal = true
	}
	return nil
}

func (v *StreamEventValidator) CheckFinished() error {
	if !v.terminal {
		return NewProtocolViolationError("upstream SSE stream terminated without completion or error event")
	}
	return nil
}

// AssembledToolCall stores a complete tool call reassembled from streaming events.
type AssembledToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// AssembledResponse captures normalized text, thinking, tool calls, finish reason,
// and final usage directly during streaming for archive and billing without holding raw SSE frames.
type AssembledResponse struct {
	Text         string
	Thinking     string
	ToolCalls    []AssembledToolCall
	FinishReason string
	Truncated    bool
	Error        *string
	Usage        *Usage
}

type StreamResponseAssembler struct {
	text       strings.Builder
	thinking   strings.Builder
	toolByIdx  map[int]*assembledToolState
	toolOrder  []int
	finish     string
	errMsg     *string
	usage      *Usage
	terminated bool
}

type assembledToolState struct {
	id   string
	name string
	args strings.Builder
}

func NewStreamResponseAssembler() *StreamResponseAssembler {
	return &StreamResponseAssembler{
		toolByIdx: make(map[int]*assembledToolState),
	}
}

func (a *StreamResponseAssembler) Observe(ev StreamEvent) {
	switch ev.Kind {
	case EventContentBlockStart:
		if ev.BlockType == ContentToolCall {
			st := &assembledToolState{
				id:   ev.ToolCallID,
				name: ev.ToolName,
			}
			a.toolByIdx[ev.BlockIndex] = st
			a.toolOrder = append(a.toolOrder, ev.BlockIndex)
		}
	case EventContentBlockDelta:
		switch ev.BlockType {
		case ContentThinking:
			if ev.Thinking != "" {
				a.thinking.WriteString(ev.Thinking)
			} else if ev.TextDelta != "" {
				a.thinking.WriteString(ev.TextDelta)
			}
		case ContentText, ContentRefusal:
			if ev.TextDelta != "" {
				a.text.WriteString(ev.TextDelta)
			}
		}
	case EventToolInputDelta:
		st := a.toolByIdx[ev.BlockIndex]
		if st == nil {
			st = &assembledToolState{id: ev.ToolCallID, name: ev.ToolName}
			a.toolByIdx[ev.BlockIndex] = st
			a.toolOrder = append(a.toolOrder, ev.BlockIndex)
		}
		if st.id == "" && ev.ToolCallID != "" {
			st.id = ev.ToolCallID
		}
		if st.name == "" && ev.ToolName != "" {
			st.name = ev.ToolName
		}
		st.args.WriteString(ev.ToolArgsJSON)
	case EventThinkingBlockCompleted:
		if a.thinking.Len() == 0 && len(ev.Replay.Summary) > 0 {
			for _, part := range ev.Replay.Summary {
				a.thinking.WriteString(part)
			}
		}
	case EventUsage:
		if ev.Usage != nil {
			u := *ev.Usage
			a.usage = &u
		}
	case EventResponseCompleted:
		if ev.FinishReason != "" {
			a.finish = string(ev.FinishReason)
		}
		if ev.Usage != nil {
			u := *ev.Usage
			a.usage = &u
		}
		a.terminated = true
	case EventError:
		if ev.Error != nil {
			msg := ev.Error.Message
			a.errMsg = &msg
		}
		a.finish = string(FinishError)
		a.terminated = true
	}
}

func (a *StreamResponseAssembler) Finalize(truncated bool) AssembledResponse {
	calls := make([]AssembledToolCall, 0, len(a.toolOrder))
	for _, idx := range a.toolOrder {
		st := a.toolByIdx[idx]
		if st == nil {
			continue
		}
		calls = append(calls, AssembledToolCall{
			ID:        st.id,
			Name:      st.name,
			Arguments: st.args.String(),
		})
	}
	finish := a.finish
	if finish == "" && truncated {
		finish = "client_disconnected"
	}
	return AssembledResponse{
		Text:         a.text.String(),
		Thinking:     a.thinking.String(),
		ToolCalls:    calls,
		FinishReason: finish,
		Truncated:    truncated || !a.terminated,
		Error:        a.errMsg,
		Usage:        a.usage,
	}
}
