package protocol

import (
	"fmt"
	"strconv"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

func decodeAnthropicResponse(body []byte) (*Response, error) {
	cur := jsonx.NewCursor(body)
	resp := &Response{
		Message:      Message{Role: RoleAssistant},
		FinishReason: FinishStop,
	}
	var stopReason string
	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "id":
			v, e := cur.ReadString()
			resp.ID = v
			return e
		case "model":
			v, e := cur.ReadString()
			resp.Model = v
			return e
		case "content":
			return cur.ReadArray(func(_ int) error {
				blk, e := decodeAnthropicBlock(&cur)
				if e == nil {
					resp.Message.Content = append(resp.Message.Content, blk)
				}
				return e
			})
		case "stop_reason":
			if cur.TryConsumeNull() {
				return nil
			}
			sr, e := cur.ReadString()
			stopReason = sr
			return e
		case "stop_sequence":
			if cur.TryConsumeNull() {
				return nil
			}
			sequence, e := cur.ReadString()
			if e == nil {
				resp.AnthropicStopSequence = &sequence
			}
			return e
		case "stop_details":
			details, e := readAnthropicStopDetails(&cur)
			resp.AnthropicStopDetails = details
			return e
		case "usage":
			if cur.TryConsumeNull() {
				return nil
			}
			u, e := decodeAnthropicUsage(&cur)
			if e == nil {
				resp.Usage = &u
			}
			return e
		default:
			return cur.SkipValue()
		}
	})
	if err != nil {
		return nil, NewProtocolViolationError(fmt.Sprintf("decode anthropic response: %v", err))
	}
	resp.AnthropicStopReason = stopReason
	if stopReason == "" {
		return nil, NewProtocolViolationError("anthropic response is missing stop_reason")
	}
	resp.FinishReason = mapAnthropicStopReason(stopReason)
	if (stopReason == "stop_sequence") != (resp.AnthropicStopSequence != nil) {
		return nil, NewProtocolViolationError("anthropic stop_sequence does not match stop_reason")
	}
	return resp, nil
}

func readAnthropicStopDetails(cur *jsonx.Cursor) ([]byte, error) {
	raw, err := cur.ReadRawValue()
	if err != nil {
		return nil, err
	}
	value := jsonx.NewCursor(raw)
	if value.TryConsumeNull() {
		if err := value.ExpectEOF(); err != nil {
			return nil, err
		}
		return raw, nil
	}
	if _, err := parseJSONObjectBytes(raw); err != nil {
		return nil, NewInvalidRequestError("stop_details must be an object or null", "stop_details")
	}
	return raw, nil
}

func validateAnthropicStopDetails(raw []byte) error {
	if raw == nil {
		return nil
	}
	cur := jsonx.NewCursor(raw)
	if cur.TryConsumeNull() {
		if err := cur.ExpectEOF(); err != nil {
			return NewInvalidRequestError("invalid stop_details JSON", "stop_details")
		}
		return nil
	}
	if _, err := parseJSONObjectBytes(raw); err != nil {
		return NewInvalidRequestError("stop_details must be an object or null", "stop_details")
	}
	return nil
}

func decodeAnthropicUsage(cur *jsonx.Cursor) (Usage, error) {
	var u Usage
	var cacheWriteSeen bool
	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "input_tokens":
			v, e := readUsageTokenCount(cur, "usage.input_tokens")
			u.InputTokens = v
			return e
		case "output_tokens":
			v, e := readUsageTokenCount(cur, "usage.output_tokens")
			u.OutputTokens = v
			return e
		case "cache_read_input_tokens":
			v, e := readUsageTokenCount(cur, "usage.cache_read_input_tokens")
			u.CacheReadTokens = v
			return e
		case "cache_creation_input_tokens":
			v, e := readUsageTokenCount(cur, "usage.cache_creation_input_tokens")
			u.CacheWriteTokens = v
			cacheWriteSeen = e == nil
			return e
		case "cache_creation":
			var e error
			u.CacheWriteBreakdown, e = decodeCacheWriteBreakdown(
				cur, ProtocolAnthropicMessages, "ephemeral_5m_input_tokens", "ephemeral_1h_input_tokens",
			)
			return e
		case "output_tokens_details":
			if cur.TryConsumeNull() {
				return nil
			}
			return cur.ReadObject(func(detailKey []byte) error {
				if string(detailKey) == "thinking_tokens" {
					v, e := readUsageTokenCount(cur, "usage.output_tokens_details.thinking_tokens")
					u.ReasoningTokens = v
					return e
				}
				return cur.SkipValue()
			})
		default:
			return cur.SkipValue()
		}
	})
	if err != nil {
		return Usage{}, err
	}
	if u.CacheWriteBreakdown != nil {
		breakdownTotal, err := cacheWriteBreakdownTotal(u.CacheWriteBreakdown)
		if err != nil {
			return Usage{}, err
		}
		if cacheWriteSeen && u.CacheWriteTokens != breakdownTotal {
			return Usage{}, NewProtocolViolationError("Anthropic cache_creation_input_tokens does not match cache_creation details")
		}
		u.CacheWriteTokens = breakdownTotal
	}
	if u.ReasoningTokens > u.OutputTokens {
		return Usage{}, NewProtocolViolationError("Anthropic thinking_tokens exceed output_tokens")
	}
	return u, nil
}

func encodeAnthropicResponse(resp *Response, dst []byte) ([]byte, error) {
	if resp.Message.OpenAIResponsesPhase != "" {
		return nil, NewUnsupportedCapabilityError("OpenAI Responses assistant message phase cannot be represented in anthropic_messages")
	}
	if err := validateCacheWriteBreakdown(ProtocolAnthropicMessages, resp.Usage); err != nil {
		return nil, err
	}
	if hasOpenAIResponsesAnnotations(resp.Message.Content) {
		return nil, NewUnsupportedCapabilityError("OpenAI Responses annotations cannot be represented in anthropic_messages")
	}
	dst = append(dst, `{"id":`...)
	dst = jsonx.AppendEscapedJSONString(dst, resp.ID)
	dst = append(dst, `,"type":"message","role":"assistant","model":`...)
	dst = jsonx.AppendEscapedJSONString(dst, resp.Model)
	dst = append(dst, `,"content":[`...)
	for i, b := range resp.Message.Content {
		if i > 0 {
			dst = append(dst, ',')
		}
		if b.Type == ContentRefusal {
			dst = append(dst, `{"type":"text","text":`...)
			dst = b.Text.WriteJSONString(dst)
			dst = append(dst, '}')
			continue
		}
		var err error
		dst, err = encodeAnthropicBlock(dst, b)
		if err != nil {
			return nil, err
		}
	}
	dst = append(dst, `],"stop_reason":`...)
	stopReason := resp.AnthropicStopReason
	if stopReason == "" {
		stopReason = mapFinishReasonToAnthropic(resp.FinishReason)
	}
	dst = jsonx.AppendEscapedJSONString(dst, stopReason)
	dst = append(dst, `,"stop_sequence":`...)
	if resp.AnthropicStopSequence == nil {
		dst = append(dst, "null"...)
	} else {
		dst = jsonx.AppendEscapedJSONString(dst, *resp.AnthropicStopSequence)
	}
	if resp.AnthropicStopDetails == nil {
		dst = append(dst, `,"stop_details":null`...)
	} else {
		if err := validateAnthropicStopDetails(resp.AnthropicStopDetails); err != nil {
			return nil, err
		}
		comma := true
		var detailsErr error
		dst, detailsErr = appendRawJSONField(dst, &comma, "stop_details", resp.AnthropicStopDetails)
		if detailsErr != nil {
			return nil, detailsErr
		}
	}
	if resp.Usage != nil {
		dst = append(dst, `,"usage":`...)
		dst = appendAnthropicUsage(dst, *resp.Usage)
	}
	dst = append(dst, '}')
	return dst, nil
}

func appendAnthropicUsage(dst []byte, u Usage) []byte {
	dst = append(dst, `{"input_tokens":`...)
	dst = strconv.AppendUint(dst, u.InputTokens, 10)
	dst = append(dst, `,"cache_creation_input_tokens":`...)
	dst = strconv.AppendUint(dst, u.CacheWriteTokens, 10)
	dst = append(dst, `,"cache_read_input_tokens":`...)
	dst = strconv.AppendUint(dst, u.CacheReadTokens, 10)
	dst = append(dst, `,"output_tokens":`...)
	dst = strconv.AppendUint(dst, u.OutputTokens, 10)
	if details := u.CacheWriteBreakdown; details != nil && details.Protocol == ProtocolAnthropicMessages {
		dst = append(dst, `,"cache_creation":{"ephemeral_5m_input_tokens":`...)
		dst = strconv.AppendUint(dst, details.ShortTTLTokens, 10)
		dst = append(dst, `,"ephemeral_1h_input_tokens":`...)
		dst = strconv.AppendUint(dst, details.LongTTLTokens, 10)
		dst = append(dst, '}')
	}
	if u.ReasoningTokens > 0 {
		dst = append(dst, `,"output_tokens_details":{"thinking_tokens":`...)
		dst = strconv.AppendUint(dst, u.ReasoningTokens, 10)
		dst = append(dst, '}')
	}
	dst = append(dst, '}')
	return dst
}

func mapAnthropicStopReason(sr string) FinishReason {
	switch sr {
	case "max_tokens":
		return FinishLength
	case "model_context_window_exceeded", "server_timeout":
		return FinishLength
	case "tool_use":
		return FinishToolCalls
	case "refusal":
		return FinishContentFilter
	case "end_turn", "stop_sequence":
		return FinishStop
	default:
		return FinishError
	}
}

func mapFinishReasonToAnthropic(fr FinishReason) string {
	switch fr {
	case FinishLength:
		return "max_tokens"
	case FinishToolCalls:
		return "tool_use"
	case FinishContentFilter:
		return "refusal"
	default:
		return "end_turn"
	}
}

// --- Streaming Reader & Writer for anthropic_messages ---
