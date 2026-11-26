package protocol

import (
	"strconv"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

type openAIChatStreamWriter struct {
	ctx        StreamWriteContext
	respID     string
	sentRole   bool
	toolIndex  map[int]int
	nextTool   int
	lastUsage  *Usage
	terminated bool
}

func newOpenAIChatStreamWriter(ctx StreamWriteContext) *openAIChatStreamWriter {
	return &openAIChatStreamWriter{
		ctx:       ctx,
		toolIndex: make(map[int]int),
	}
}

func (w *openAIChatStreamWriter) WriteEvent(ev StreamEvent, dst []byte) ([]byte, error) {
	if ev.OpenAIResponsesPhase != "" {
		return nil, NewUnsupportedCapabilityError("OpenAI Responses assistant message phase cannot be represented in openai_chat")
	}
	if err := validateStreamCompletion(ProtocolOpenAIChat, ev); err != nil {
		return nil, err
	}
	if err := validateCacheWriteBreakdown(ProtocolOpenAIChat, ev.Usage); err != nil {
		return nil, err
	}
	if ev.ResponseID != "" && w.respID == "" {
		w.respID = ev.ResponseID
	}
	switch ev.Kind {
	case EventResponseStart, EventMessageStart:
		if !w.sentRole {
			w.sentRole = true
			payload := w.buildChunkPrefix(nil)
			payload = append(payload, `[{"index":0,"delta":{"role":"assistant","content":""},"finish_reason":null}]}`...)
			dst = AppendSSEDataFrame(dst, payload)
		}
	case EventContentBlockDelta:
		switch ev.BlockType {
		case ContentThinking:
			return nil, NewUnsupportedCapabilityError("thinking replay cannot be represented in openai_chat")
		case ContentText:
			payload := w.buildChunkPrefix(nil)
			payload = append(payload, `[{"index":0,"delta":{"content":`...)
			payload = jsonx.AppendEscapedJSONString(payload, ev.TextDelta)
			payload = append(payload, `},"finish_reason":null}]}`...)
			dst = AppendSSEDataFrame(dst, payload)
		case ContentRefusal:
			payload := w.buildChunkPrefix(nil)
			payload = append(payload, `[{"index":0,"delta":{"refusal":`...)
			payload = jsonx.AppendEscapedJSONString(payload, ev.TextDelta)
			payload = append(payload, `},"finish_reason":null}]}`...)
			dst = AppendSSEDataFrame(dst, payload)
		}
	case EventCitationsDelta:
		return nil, NewUnsupportedCapabilityError("Anthropic streaming citations cannot be represented in openai_chat")
	case EventResponsesAnnotation:
		return nil, NewUnsupportedCapabilityError("OpenAI Responses annotations cannot be represented in openai_chat")
	case EventContentBlockStart:
		if ev.BlockType == ContentThinking {
			return nil, NewUnsupportedCapabilityError("thinking replay cannot be represented in openai_chat")
		}
		if ev.BlockType == ContentToolCall {
			ti, ok := w.toolIndex[ev.BlockIndex]
			if !ok {
				ti = w.nextTool
				w.nextTool++
				w.toolIndex[ev.BlockIndex] = ti
			}
			payload := w.buildChunkPrefix(nil)
			payload = append(payload, `[{"index":0,"delta":{"tool_calls":[{"index":`...)
			payload = strconv.AppendInt(payload, int64(ti), 10)
			payload = append(payload, `,"id":`...)
			payload = jsonx.AppendEscapedJSONString(payload, ev.ToolCallID)
			payload = append(payload, `,"type":"function","function":{"name":`...)
			payload = jsonx.AppendEscapedJSONString(payload, ev.ToolName)
			payload = append(payload, `,"arguments":""}}]},"finish_reason":null}]}`...)
			dst = AppendSSEDataFrame(dst, payload)
		}
	case EventToolInputDelta:
		ti, ok := w.toolIndex[ev.BlockIndex]
		if !ok {
			ti = w.nextTool
			w.nextTool++
			w.toolIndex[ev.BlockIndex] = ti
		}
		payload := w.buildChunkPrefix(nil)
		payload = append(payload, `[{"index":0,"delta":{"tool_calls":[{"index":`...)
		payload = strconv.AppendInt(payload, int64(ti), 10)
		payload = append(payload, `,"function":{"arguments":`...)
		payload = jsonx.AppendEscapedJSONString(payload, ev.ToolArgsJSON)
		payload = append(payload, `}}]},"finish_reason":null}]}`...)
		dst = AppendSSEDataFrame(dst, payload)
	case EventThinkingSignatureDelta, EventThinkingBlockCompleted:
		return nil, NewUnsupportedCapabilityError("thinking replay cannot be represented in openai_chat")
	case EventUsage:
		if ev.Usage != nil {
			u := *ev.Usage
			w.lastUsage = &u
		}
	case EventResponseCompleted:
		if err := validateAnthropicStopMetadataForOpenAI(ev.AnthropicStopReason, ev.AnthropicStopSequence, ev.AnthropicStopDetails); err != nil {
			return nil, err
		}
		if ev.Usage != nil {
			u := *ev.Usage
			w.lastUsage = &u
		}
		if !w.terminated {
			w.terminated = true
			payload := w.buildChunkPrefix(nil)
			payload = append(payload, `[{"index":0,"delta":{},"finish_reason":`...)
			payload = jsonx.AppendEscapedJSONString(payload, mapFinishReasonToChat(ev.FinishReason))
			payload = append(payload, `}]}`...)
			dst = AppendSSEDataFrame(dst, payload)
			if w.ctx.IncludeUsage && w.lastUsage != nil {
				uPayload := w.buildUsageChunk(*w.lastUsage)
				dst = AppendSSEDataFrame(dst, uPayload)
			}
			dst = append(dst, FrameOpenAIDone...)
		}
	case EventError:
		if !w.terminated {
			w.terminated = true
			if ev.Error != nil {
				_, errJSON, encodeErr := EncodeError(ProtocolOpenAIChat, *ev.Error, nil)
				if encodeErr != nil {
					return nil, encodeErr
				}
				dst = AppendSSEDataFrame(dst, errJSON)
			}
			dst = append(dst, FrameOpenAIDone...)
		}
	}
	return dst, nil
}

func (w *openAIChatStreamWriter) buildChunkPrefix(dst []byte) []byte {
	id := w.respID
	if id == "" {
		id = "chatcmpl_hyperllm"
	}
	dst = append(dst, `{"id":`...)
	dst = jsonx.AppendEscapedJSONString(dst, id)
	dst = append(dst, `,"object":"chat.completion.chunk","model":`...)
	dst = jsonx.AppendEscapedJSONString(dst, w.ctx.Model)
	dst = append(dst, `,"choices":`...)
	return dst
}

func (w *openAIChatStreamWriter) buildUsageChunk(u Usage) []byte {
	payload := w.buildChunkPrefix(nil)
	payload = append(payload, `[]`...)
	payload = append(payload, `,"usage":`...)
	payload = appendOpenAIChatUsage(payload, u)
	payload = append(payload, '}')
	return payload
}

// Unused import prevention if strings isn't used elsewhere in file:
