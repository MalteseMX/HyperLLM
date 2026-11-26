package protocol

import (
	"fmt"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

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
