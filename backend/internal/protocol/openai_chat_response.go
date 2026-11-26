package protocol

import (
	"fmt"
	"strconv"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

func decodeOpenAIChatResponse(body []byte) (*Response, error) {
	cur := jsonx.NewCursor(body)
	resp := &Response{
		Message:      Message{Role: RoleAssistant},
		FinishReason: FinishStop,
	}
	var finishReasonSeen bool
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
		case "choices":
			return cur.ReadArray(func(idx int) error {
				if idx > 0 {
					return cur.SkipValue()
				}
				return cur.ReadObject(func(ck []byte) error {
					switch string(ck) {
					case "message":
						m, e := decodeChatMessage(&cur)
						if e == nil {
							resp.Message = m
						}
						return e
					case "finish_reason":
						if cur.TryConsumeNull() {
							return NewProtocolViolationError("openai_chat finish_reason must not be null in a synchronous response")
						}
						fr, e := cur.ReadString()
						if e != nil {
							return e
						}
						mapped, mapErr := parseChatFinishReason(fr)
						if mapErr != nil {
							return mapErr
						}
						resp.FinishReason = mapped
						finishReasonSeen = true
						return nil
					default:
						return cur.SkipValue()
					}
				})
			})
		case "usage":
			if cur.TryConsumeNull() {
				return nil
			}
			u, e := decodeOpenAIChatUsage(&cur)
			if e == nil {
				resp.Usage = &u
			}
			return e
		default:
			return cur.SkipValue()
		}
	})
	if err != nil {
		return nil, NewProtocolViolationError(fmt.Sprintf("decode openai_chat response: %v", err))
	}
	if !finishReasonSeen {
		return nil, NewProtocolViolationError("openai_chat synchronous response is missing finish_reason")
	}
	return resp, nil
}

func decodeOpenAIChatUsage(cur *jsonx.Cursor) (Usage, error) {
	var promptTokens, completionTokens, cachedTokens, cacheWriteTokens, reasoningTokens uint64
	var totalTokens uint64
	var promptTokensSeen, completionTokensSeen, totalTokensSeen bool
	err := cur.ReadObject(func(uk []byte) error {
		switch string(uk) {
		case "prompt_tokens":
			v, e := readUsageTokenCount(cur, "usage.prompt_tokens")
			promptTokens = v
			promptTokensSeen = e == nil
			return e
		case "completion_tokens":
			v, e := readUsageTokenCount(cur, "usage.completion_tokens")
			completionTokens = v
			completionTokensSeen = e == nil
			return e
		case "total_tokens":
			v, e := readUsageTokenCount(cur, "usage.total_tokens")
			totalTokens = v
			totalTokensSeen = e == nil
			return e
		case "prompt_tokens_details":
			if cur.TryConsumeNull() {
				return nil
			}
			return cur.ReadObject(func(dk []byte) error {
				switch string(dk) {
				case "cached_tokens":
					v, e := readUsageTokenCount(cur, "usage.prompt_tokens_details.cached_tokens")
					cachedTokens = v
					return e
				case "cache_write_tokens":
					v, e := readUsageTokenCount(cur, "usage.prompt_tokens_details.cache_write_tokens")
					cacheWriteTokens = v
					return e
				default:
					return cur.SkipValue()
				}
			})
		case "completion_tokens_details":
			if cur.TryConsumeNull() {
				return nil
			}
			return cur.ReadObject(func(dk []byte) error {
				if string(dk) == "reasoning_tokens" {
					v, e := readUsageTokenCount(cur, "usage.completion_tokens_details.reasoning_tokens")
					reasoningTokens = v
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
	if !promptTokensSeen || !completionTokensSeen || !totalTokensSeen {
		return Usage{}, NewProtocolViolationError("OpenAI chat usage requires prompt_tokens, completion_tokens, and total_tokens")
	}
	if totalTokens != promptTokens+completionTokens {
		return Usage{}, NewProtocolViolationError("OpenAI chat total_tokens does not equal prompt_tokens plus completion_tokens")
	}
	if cachedTokens > promptTokens || cacheWriteTokens > promptTokens-cachedTokens {
		return Usage{}, NewProtocolViolationError("OpenAI chat cache token details exceed prompt_tokens")
	}
	if reasoningTokens > completionTokens {
		return Usage{}, NewProtocolViolationError("OpenAI chat reasoning_tokens exceed completion_tokens")
	}
	return NormalizeOpenAIUsage(promptTokens, completionTokens, cachedTokens, cacheWriteTokens, reasoningTokens), nil
}

func encodeOpenAIChatResponse(resp *Response, dst []byte) ([]byte, error) {
	if resp.Message.OpenAIResponsesPhase != "" {
		return nil, NewUnsupportedCapabilityError("OpenAI Responses assistant message phase cannot be represented in openai_chat")
	}
	if err := validateCacheWriteBreakdown(ProtocolOpenAIChat, resp.Usage); err != nil {
		return nil, err
	}
	if hasOpenAIResponsesAnnotations(resp.Message.Content) {
		return nil, NewUnsupportedCapabilityError("OpenAI Responses annotations cannot be represented in openai_chat")
	}
	if err := validateAnthropicStopMetadataForOpenAI(resp.AnthropicStopReason, resp.AnthropicStopSequence, resp.AnthropicStopDetails); err != nil {
		return nil, err
	}
	if hasAnthropicCitations(resp.Message.Content) {
		return nil, NewUnsupportedCapabilityError("Anthropic text citations cannot be represented in openai_chat")
	}
	if hasAnthropicBlockOptions(resp.Message.Content) {
		return nil, NewUnsupportedCapabilityError("Anthropic content-block cache control cannot be represented in openai_chat")
	}
	dst = append(dst, `{"id":`...)
	dst = jsonx.AppendEscapedJSONString(dst, resp.ID)
	dst = append(dst, `,"object":"chat.completion","model":`...)
	dst = jsonx.AppendEscapedJSONString(dst, resp.Model)
	dst = append(dst, `,"choices":[{"index":0,"message":`...)
	var dummyFirst = true
	var err error
	dst, err = encodeChatMessage(dst, &dummyFirst, resp.Message)
	if err != nil {
		return nil, err
	}
	dst = append(dst, `,"finish_reason":`...)
	dst = jsonx.AppendEscapedJSONString(dst, mapFinishReasonToChat(resp.FinishReason))
	dst = append(dst, `}]`...)
	if resp.Usage != nil {
		dst = append(dst, `,"usage":`...)
		dst = appendOpenAIChatUsage(dst, *resp.Usage)
	}
	dst = append(dst, '}')
	return dst, nil
}

func appendOpenAIChatUsage(dst []byte, u Usage) []byte {
	promptTotal := u.OpenAIPromptTotal()
	dst = append(dst, `{"prompt_tokens":`...)
	dst = strconv.AppendUint(dst, promptTotal, 10)
	dst = append(dst, `,"completion_tokens":`...)
	dst = strconv.AppendUint(dst, u.OutputTokens, 10)
	dst = append(dst, `,"total_tokens":`...)
	dst = strconv.AppendUint(dst, promptTotal+u.OutputTokens, 10)
	if u.CacheReadTokens > 0 || u.CacheWriteTokens > 0 {
		dst = append(dst, `,"prompt_tokens_details":{`...)
		first := true
		if u.CacheReadTokens > 0 {
			dst = append(dst, `"cached_tokens":`...)
			dst = strconv.AppendUint(dst, u.CacheReadTokens, 10)
			first = false
		}
		if u.CacheWriteTokens > 0 {
			if !first {
				dst = append(dst, ',')
			}
			dst = append(dst, `"cache_write_tokens":`...)
			dst = strconv.AppendUint(dst, u.CacheWriteTokens, 10)
		}
		dst = append(dst, '}')
	}
	if u.ReasoningTokens > 0 {
		dst = append(dst, `,"completion_tokens_details":{"reasoning_tokens":`...)
		dst = strconv.AppendUint(dst, u.ReasoningTokens, 10)
		dst = append(dst, '}')
	}
	dst = append(dst, '}')
	return dst
}

func parseChatFinishReason(fr string) (FinishReason, error) {
	switch fr {
	case "length":
		return FinishLength, nil
	case "tool_calls":
		return FinishToolCalls, nil
	case "content_filter":
		return FinishContentFilter, nil
	case "function_call":
		return FinishToolCalls, nil
	case "stop":
		return FinishStop, nil
	default:
		return FinishStop, NewProtocolViolationError("openai_chat has an unknown finish_reason")
	}
}

func mapFinishReasonToChat(fr FinishReason) string {
	switch fr {
	case FinishLength:
		return "length"
	case FinishToolCalls:
		return "tool_calls"
	case FinishContentFilter:
		return "content_filter"
	default:
		return "stop"
	}
}

// --- Streaming Reader & Writer for openai_chat ---
