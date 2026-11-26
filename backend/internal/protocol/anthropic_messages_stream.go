package protocol

import (
	"fmt"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

type anthropicStreamReader struct {
	sse                 *SseDecoder
	blockStates         map[int]anthropicStreamBlockState
	nextBlockIndex      int
	messageStarted      bool
	messageDeltaSeen    bool
	pendingUsage        *Usage
	pendingFinish       FinishReason
	pendingStopReason   string
	pendingStopSequence *string
	pendingStopDetails  []byte
	emittedDone         bool
}

type anthropicStreamBlockState struct {
	contentType        ContentType
	isRedactedThinking bool
}

func newAnthropicStreamReader() *anthropicStreamReader {
	return &anthropicStreamReader{
		sse:           NewSseDecoder(),
		blockStates:   make(map[int]anthropicStreamBlockState),
		pendingFinish: FinishStop,
	}
}

func (r *anthropicStreamReader) requireActiveBlock(index int, contentType ContentType) error {
	block, ok := r.blockStates[index]
	if !ok {
		return NewProtocolViolationError("anthropic content delta references an unknown block")
	}
	if block.contentType != contentType || block.isRedactedThinking {
		return NewProtocolViolationError("anthropic content delta does not match its block type")
	}
	return nil
}

func (r *anthropicStreamReader) Feed(chunk []byte, emit func(StreamEvent) error) error {
	return r.sse.Feed(chunk, func(event, data []byte) error {
		return r.handleEvent(string(event), data, emit)
	})
}

func (r *anthropicStreamReader) Finish(emit func(StreamEvent) error) error {
	if err := r.sse.Finish(); err != nil {
		return err
	}
	if !r.emittedDone {
		return NewProtocolViolationError("anthropic SSE stream ended without message_stop or error")
	}
	return nil
}

func (r *anthropicStreamReader) flushStop(emit func(StreamEvent) error) error {
	if r.emittedDone {
		return nil
	}
	r.emittedDone = true
	if r.pendingUsage != nil {
		if err := emit(StreamEvent{Kind: EventUsage, Usage: r.pendingUsage}); err != nil {
			return err
		}
		r.pendingUsage = nil
	}
	openToolCallBlock := false
	for _, block := range r.blockStates {
		openToolCallBlock = block.contentType == ContentToolCall
	}
	return emit(StreamEvent{
		Kind:                  EventResponseCompleted,
		FinishReason:          r.pendingFinish,
		AnthropicStopReason:   r.pendingStopReason,
		AnthropicStopSequence: r.pendingStopSequence,
		AnthropicStopDetails:  r.pendingStopDetails,
		OpenToolCallBlock:     openToolCallBlock,
	})
}

func (r *anthropicStreamReader) handleEvent(eventName string, data []byte, emit func(StreamEvent) error) error {
	if r.emittedDone {
		return NewProtocolViolationError("anthropic emitted an event after termination")
	}
	cur := jsonx.NewCursor(data)
	switch eventName {
	case "message_start":
		if r.messageStarted {
			return NewProtocolViolationError("anthropic emitted more than one message_start")
		}
		var id, model string
		var initUsage *Usage
		if err := cur.ReadObject(func(key []byte) error {
			if string(key) == "message" {
				return cur.ReadObject(func(mk []byte) error {
					switch string(mk) {
					case "id":
						v, e := cur.ReadString()
						id = v
						return e
					case "model":
						v, e := cur.ReadString()
						model = v
						return e
					case "usage":
						if cur.TryConsumeNull() {
							return nil
						}
						u, e := decodeAnthropicUsage(&cur)
						if e == nil {
							initUsage = &u
						}
						return e
					default:
						return cur.SkipValue()
					}
				})
			}
			return cur.SkipValue()
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse anthropic message_start: %v", err))
		}
		if initUsage != nil {
			r.pendingUsage = initUsage
		}
		r.messageStarted = true
		return emit(StreamEvent{Kind: EventMessageStart, ResponseID: id, Model: model})

	case "content_block_start":
		if !r.messageStarted || r.messageDeltaSeen {
			return NewProtocolViolationError("anthropic content_block_start is outside the content phase")
		}
		if len(r.blockStates) != 0 {
			return NewProtocolViolationError("anthropic started a content block before stopping the previous block")
		}
		var idx int
		var indexSeen bool
		var blk ContentBlock
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "index":
				v, e := cur.ReadInt()
				idx = v
				indexSeen = e == nil
				return e
			case "content_block":
				b, e := decodeAnthropicBlock(&cur)
				blk = b
				return e
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse anthropic content_block_start: %v", err))
		}
		if !indexSeen || idx != r.nextBlockIndex {
			return NewProtocolViolationError("anthropic content block index is missing or out of order")
		}
		r.nextBlockIndex++
		r.blockStates[idx] = anthropicStreamBlockState{
			contentType:        blk.Type,
			isRedactedThinking: blk.Type == ContentThinking && blk.Replay.Redacted,
		}
		return emit(StreamEvent{
			Kind:       EventContentBlockStart,
			BlockIndex: idx,
			BlockType:  blk.Type,
			ToolCallID: blk.ToolCallID,
			ToolName:   blk.ToolName,
			Replay:     blk.Replay,
		})

	case "content_block_delta":
		if !r.messageStarted || r.messageDeltaSeen {
			return NewProtocolViolationError("anthropic content_block_delta is outside the content phase")
		}
		var idx int
		var indexSeen bool
		var deltaType, text, thinking, sig, partialJSON string
		var citation []byte
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "index":
				v, e := cur.ReadInt()
				idx = v
				indexSeen = e == nil
				return e
			case "delta":
				return cur.ReadObject(func(dk []byte) error {
					switch string(dk) {
					case "type":
						v, e := cur.ReadString()
						deltaType = v
						return e
					case "text":
						v, e := cur.ReadString()
						text = v
						return e
					case "thinking":
						v, e := cur.ReadString()
						thinking = v
						return e
					case "signature":
						v, e := cur.ReadString()
						sig = v
						return e
					case "partial_json":
						v, e := cur.ReadString()
						partialJSON = v
						return e
					case "citation":
						raw, e := cur.ReadRawValue()
						if e != nil {
							return e
						}
						citation, e = parseJSONObjectBytes(raw)
						return e
					default:
						return cur.SkipValue()
					}
				})
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse anthropic content_block_delta: %v", err))
		}
		if !indexSeen {
			return NewProtocolViolationError("anthropic content_block_delta is missing its block index")
		}
		switch deltaType {
		case "text_delta":
			if err := r.requireActiveBlock(idx, ContentText); err != nil {
				return err
			}
			return emit(StreamEvent{Kind: EventContentBlockDelta, BlockIndex: idx, BlockType: ContentText, TextDelta: text})
		case "thinking_delta":
			if err := r.requireActiveBlock(idx, ContentThinking); err != nil {
				return err
			}
			return emit(StreamEvent{Kind: EventContentBlockDelta, BlockIndex: idx, BlockType: ContentThinking, Thinking: thinking})
		case "signature_delta":
			if err := r.requireActiveBlock(idx, ContentThinking); err != nil {
				return err
			}
			return emit(StreamEvent{Kind: EventThinkingSignatureDelta, BlockIndex: idx, BlockType: ContentThinking, Signature: sig})
		case "input_json_delta":
			if err := r.requireActiveBlock(idx, ContentToolCall); err != nil {
				return err
			}
			return emit(StreamEvent{Kind: EventToolInputDelta, BlockIndex: idx, ToolArgsJSON: partialJSON})
		case "citations_delta":
			if err := r.requireActiveBlock(idx, ContentText); err != nil {
				return err
			}
			if citation == nil {
				return NewProtocolViolationError("anthropic citations_delta is missing citation")
			}
			return emit(StreamEvent{Kind: EventCitationsDelta, BlockIndex: idx, BlockType: ContentText, Citation: citation})
		default:
			return NewProtocolViolationError("anthropic content_block_delta has an unknown delta type")
		}

	case "content_block_stop":
		if !r.messageStarted || r.messageDeltaSeen {
			return NewProtocolViolationError("anthropic content_block_stop is outside the content phase")
		}
		var idx int
		var indexSeen bool
		if err := cur.ReadObject(func(key []byte) error {
			if string(key) == "index" {
				v, e := cur.ReadInt()
				idx = v
				indexSeen = e == nil
				return e
			}
			return cur.SkipValue()
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse anthropic content_block_stop: %v", err))
		}
		if !indexSeen {
			return NewProtocolViolationError("anthropic content_block_stop is missing its block index")
		}
		block, ok := r.blockStates[idx]
		if !ok {
			return NewProtocolViolationError("anthropic content_block_stop references an unknown block")
		}
		delete(r.blockStates, idx)
		return emit(StreamEvent{Kind: EventContentBlockStop, BlockIndex: idx, BlockType: block.contentType})

	case "message_delta":
		if !r.messageStarted {
			return NewProtocolViolationError("anthropic message_delta arrived before message_start")
		}
		for _, block := range r.blockStates {
			if block.contentType != ContentToolCall {
				return NewProtocolViolationError("anthropic message_delta arrived before the content block stopped")
			}
		}
		var stopReason string
		var stopSequence *string
		var stopDetails []byte
		var deltaUsage *Usage
		if err := cur.ReadObject(func(key []byte) error {
			switch string(key) {
			case "delta":
				return cur.ReadObject(func(dk []byte) error {
					switch string(dk) {
					case "stop_reason":
						if cur.TryConsumeNull() {
							return nil
						}
						v, e := cur.ReadString()
						stopReason = v
						return e
					case "stop_sequence":
						if cur.TryConsumeNull() {
							return nil
						}
						v, e := cur.ReadString()
						if e == nil {
							stopSequence = &v
						}
						return e
					case "stop_details":
						details, e := readAnthropicStopDetails(&cur)
						stopDetails = details
						return e
					default:
						return cur.SkipValue()
					}
				})
			case "stop_details":
				details, e := readAnthropicStopDetails(&cur)
				stopDetails = details
				return e
			case "usage":
				if cur.TryConsumeNull() {
					return nil
				}
				u, e := decodeAnthropicUsage(&cur)
				if e == nil {
					deltaUsage = &u
				}
				return e
			default:
				return cur.SkipValue()
			}
		}); err != nil {
			return NewProtocolViolationError(fmt.Sprintf("parse anthropic message_delta: %v", err))
		}
		if stopReason == "" {
			return NewProtocolViolationError("anthropic message_delta is missing stop_reason")
		}
		if (stopReason == "stop_sequence") != (stopSequence != nil) {
			return NewProtocolViolationError("anthropic stop_sequence does not match stop_reason")
		}
		r.messageDeltaSeen = true
		r.pendingFinish = mapAnthropicStopReason(stopReason)
		r.pendingStopReason = stopReason
		r.pendingStopSequence = stopSequence
		r.pendingStopDetails = stopDetails
		if deltaUsage != nil {
			if r.pendingUsage == nil {
				r.pendingUsage = deltaUsage
			} else {
				if deltaUsage.InputTokens > 0 {
					r.pendingUsage.InputTokens = deltaUsage.InputTokens
				}
				if deltaUsage.CacheReadTokens > 0 {
					r.pendingUsage.CacheReadTokens = deltaUsage.CacheReadTokens
				}
				if deltaUsage.CacheWriteTokens > 0 {
					r.pendingUsage.CacheWriteTokens = deltaUsage.CacheWriteTokens
				}
				if deltaUsage.OutputTokens > 0 {
					r.pendingUsage.OutputTokens = deltaUsage.OutputTokens
				}
				if deltaUsage.ReasoningTokens > 0 {
					r.pendingUsage.ReasoningTokens = deltaUsage.ReasoningTokens
				}
				if deltaUsage.CacheWriteBreakdown != nil {
					breakdown := *deltaUsage.CacheWriteBreakdown
					r.pendingUsage.CacheWriteBreakdown = &breakdown
				}
			}
		}
		return nil

	case "message_stop":
		if !r.messageStarted || !r.messageDeltaSeen {
			return NewProtocolViolationError("anthropic message_stop arrived before the final message_delta")
		}
		return r.flushStop(emit)

	case "error":
		r.emittedDone = true
		ev := decodeAnthropicError(502, data)
		return emit(StreamEvent{Kind: EventError, Error: &ev})
	}
	return nil
}

type anthropicStreamWriter struct {
	ctx        StreamWriteContext
	respID     string
	started    bool
	openBlocks map[int]ContentType
	lastUsage  *Usage
	terminated bool
}

func newAnthropicStreamWriter(ctx StreamWriteContext) *anthropicStreamWriter {
	return &anthropicStreamWriter{
		ctx:        ctx,
		openBlocks: make(map[int]ContentType),
	}
}

func (w *anthropicStreamWriter) WriteEvent(ev StreamEvent, dst []byte) ([]byte, error) {
	if ev.OpenAIResponsesPhase != "" {
		return nil, NewUnsupportedCapabilityError("OpenAI Responses assistant message phase cannot be represented in anthropic_messages")
	}
	if err := validateStreamCompletion(ProtocolAnthropicMessages, ev); err != nil {
		return nil, err
	}
	if err := validateCacheWriteBreakdown(ProtocolAnthropicMessages, ev.Usage); err != nil {
		return nil, err
	}
	if ev.ResponseID != "" && w.respID == "" {
		w.respID = ev.ResponseID
	}
	switch ev.Kind {
	case EventResponseStart, EventMessageStart:
		if !w.started {
			w.started = true
			id := w.respID
			if id == "" {
				id = "msg_hyperllm"
			}
			p := fmt.Sprintf(`{"type":"message_start","message":{"id":%s,"type":"message","role":"assistant","model":%s,"content":[],"stop_reason":null,"usage":{"input_tokens":0,"output_tokens":0}}}`,
				string(jsonx.AppendEscapedJSONString(nil, id)),
				string(jsonx.AppendEscapedJSONString(nil, w.ctx.Model)))
			dst = AppendSSENamedFrame(dst, "message_start", []byte(p))
		}
	case EventContentBlockStart:
		if ev.BlockType == ContentThinking && ev.Replay.Source == ThinkingSourceOpenAIResponses {
			return nil, NewUnsupportedCapabilityError("OpenAI Responses reasoning replay cannot be represented in anthropic_messages")
		}
		w.openBlocks[ev.BlockIndex] = ev.BlockType
		var blkJSON string
		switch ev.BlockType {
		case ContentToolCall:
			blkJSON = fmt.Sprintf(`{"type":"tool_use","id":%s,"name":%s,"input":{}}`,
				string(jsonx.AppendEscapedJSONString(nil, ev.ToolCallID)),
				string(jsonx.AppendEscapedJSONString(nil, ev.ToolName)))
		case ContentThinking:
			if ev.Replay.Redacted {
				blkJSON = `{"type":"redacted_thinking","data":` + string(jsonx.AppendEscapedJSONString(nil, ev.Replay.RedactedData)) + `}`
			} else {
				blkJSON = `{"type":"thinking","thinking":"","signature":""}`
			}
		default:
			blkJSON = `{"type":"text","text":""}`
		}
		p := fmt.Sprintf(`{"type":"content_block_start","index":%d,"content_block":%s}`, ev.BlockIndex, blkJSON)
		dst = AppendSSENamedFrame(dst, "content_block_start", []byte(p))

	case EventContentBlockDelta:
		if _, open := w.openBlocks[ev.BlockIndex]; !open {
			blockType := ContentText
			initBlk := `{"type":"text","text":""}`
			if ev.BlockType == ContentThinking {
				blockType = ContentThinking
				initBlk = `{"type":"thinking","thinking":"","signature":""}`
			}
			w.openBlocks[ev.BlockIndex] = blockType
			dst = AppendSSENamedFrame(dst, "content_block_start",
				fmt.Appendf(nil, `{"type":"content_block_start","index":%d,"content_block":%s}`, ev.BlockIndex, initBlk))
		}
		if ev.BlockType == ContentThinking {
			txt := ev.Thinking
			if txt == "" {
				txt = ev.TextDelta
			}
			p := fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"thinking_delta","thinking":%s}}`,
				ev.BlockIndex, string(jsonx.AppendEscapedJSONString(nil, txt)))
			dst = AppendSSENamedFrame(dst, "content_block_delta", []byte(p))
		} else {
			p := fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"text_delta","text":%s}}`,
				ev.BlockIndex, string(jsonx.AppendEscapedJSONString(nil, ev.TextDelta)))
			dst = AppendSSENamedFrame(dst, "content_block_delta", []byte(p))
		}

	case EventCitationsDelta:
		citation, err := parseJSONObjectBytes(ev.Citation)
		if err != nil {
			return nil, err
		}
		if _, open := w.openBlocks[ev.BlockIndex]; !open {
			w.openBlocks[ev.BlockIndex] = ContentText
			dst = AppendSSENamedFrame(dst, "content_block_start",
				fmt.Appendf(nil, `{"type":"content_block_start","index":%d,"content_block":{"type":"text","text":""}}`, ev.BlockIndex))
		}
		p := fmt.Appendf(nil, `{"type":"content_block_delta","index":%d,"delta":{"type":"citations_delta","citation":%s}}`, ev.BlockIndex, citation)
		dst = AppendSSENamedFrame(dst, "content_block_delta", p)

	case EventResponsesAnnotation:
		return nil, NewUnsupportedCapabilityError("OpenAI Responses annotations cannot be represented in anthropic_messages")

	case EventThinkingSignatureDelta:
		p := fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"signature_delta","signature":%s}}`,
			ev.BlockIndex, string(jsonx.AppendEscapedJSONString(nil, ev.Signature)))
		dst = AppendSSENamedFrame(dst, "content_block_delta", []byte(p))

	case EventToolInputDelta:
		p := fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"input_json_delta","partial_json":%s}}`,
			ev.BlockIndex, string(jsonx.AppendEscapedJSONString(nil, ev.ToolArgsJSON)))
		dst = AppendSSENamedFrame(dst, "content_block_delta", []byte(p))

	case EventContentBlockStop:
		if _, open := w.openBlocks[ev.BlockIndex]; open {
			delete(w.openBlocks, ev.BlockIndex)
			p := fmt.Sprintf(`{"type":"content_block_stop","index":%d}`, ev.BlockIndex)
			dst = AppendSSENamedFrame(dst, "content_block_stop", []byte(p))
		}

	case EventUsage:
		if ev.Usage != nil {
			u := *ev.Usage
			w.lastUsage = &u
		}

	case EventResponseCompleted:
		if ev.Usage != nil {
			u := *ev.Usage
			w.lastUsage = &u
		}
		if !w.terminated {
			w.terminated = true
			for idx, blockType := range w.openBlocks {
				if ev.OpenToolCallBlock && blockType == ContentToolCall {
					continue
				}
				dst = AppendSSENamedFrame(dst, "content_block_stop", fmt.Appendf(nil, `{"type":"content_block_stop","index":%d}`, idx))
			}
			clear(w.openBlocks)
			var usageField string
			if w.lastUsage != nil {
				usageField = string(appendAnthropicUsage(nil, *w.lastUsage))
			} else {
				usageField = `{"input_tokens":0,"output_tokens":0}`
			}
			stopReason := ev.AnthropicStopReason
			if stopReason == "" {
				stopReason = mapFinishReasonToAnthropic(ev.FinishReason)
			}
			stopSequence := "null"
			if ev.AnthropicStopSequence != nil {
				stopSequence = string(jsonx.AppendEscapedJSONString(nil, *ev.AnthropicStopSequence))
			}
			if err := validateAnthropicStopDetails(ev.AnthropicStopDetails); err != nil {
				return nil, err
			}
			p := fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%s,"stop_sequence":%s`,
				string(jsonx.AppendEscapedJSONString(nil, stopReason)), stopSequence)
			if ev.AnthropicStopDetails != nil {
				p += `,"stop_details":` + string(ev.AnthropicStopDetails)
			}
			p += `},"usage":` + usageField + `}`
			dst = AppendSSENamedFrame(dst, "message_delta", []byte(p))
			dst = AppendSSENamedFrame(dst, "message_stop", []byte(`{"type":"message_stop"}`))
		}

	case EventError:
		if !w.terminated {
			w.terminated = true
			if ev.Error != nil {
				_, errJSON, encodeErr := EncodeError(ProtocolAnthropicMessages, *ev.Error, nil)
				if encodeErr != nil {
					return nil, encodeErr
				}
				dst = AppendSSENamedFrame(dst, "error", errJSON)
			}
		}
	}
	return dst, nil
}
