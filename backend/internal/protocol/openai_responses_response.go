package protocol

import (
	"fmt"
	"strconv"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

func decodeOpenAIResponsesResponse(body []byte) (*Response, error) {
	cur := jsonx.NewCursor(body)
	resp := &Response{
		Message:      Message{Role: RoleAssistant},
		FinishReason: FinishStop,
	}
	var status string
	var statusSeen bool
	var statusNull bool
	var hasToolCall bool
	var errorBody []byte
	var errorSeen bool
	var incompleteDetails []byte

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
		case "status":
			statusSeen = true
			if cur.TryConsumeNull() {
				statusNull = true
				return nil
			}
			v, e := cur.ReadString()
			status = v
			return e
		case "output":
			return cur.ReadArray(func(_ int) error {
				var msgs []Message
				if e := decodeResponsesInputItem(&cur, &msgs); e != nil {
					return e
				}
				for _, m := range msgs {
					if m.OpenAIResponsesPhase != "" && resp.Message.OpenAIResponsesPhase == "" {
						resp.Message.OpenAIResponsesPhase = m.OpenAIResponsesPhase
					}
					for _, b := range m.Content {
						if b.Type == ContentToolCall {
							hasToolCall = true
						}
						resp.Message.Content = append(resp.Message.Content, b)
					}
				}
				return nil
			})
		case "usage":
			if cur.TryConsumeNull() {
				return nil
			}
			u, e := decodeResponsesUsage(&cur)
			if e == nil {
				resp.Usage = &u
			}
			return e
		case "error":
			if cur.TryConsumeNull() {
				return nil
			}
			errorSeen = true
			raw, e := cur.ReadRawValue()
			errorBody = raw
			return e
		case "incomplete_details":
			raw, e := cur.ReadRawValue()
			incompleteDetails = raw
			return e
		default:
			return cur.SkipValue()
		}
	})
	if err != nil {
		return nil, NewProtocolViolationError(fmt.Sprintf("decode openai_responses response: %v", err))
	}
	details, err := parseOpenAIResponsesIncompleteDetails(incompleteDetails)
	if err != nil {
		return nil, NewProtocolViolationError(fmt.Sprintf("decode openai_responses incomplete_details: %v", err))
	}
	resp.OpenAIResponsesIncompleteDetails = incompleteDetails
	if details.object && status != "" && status != "incomplete" {
		return nil, NewProtocolViolationError("openai_responses incomplete_details requires incomplete status")
	}
	if statusSeen && !statusNull {
		switch status {
		case "completed", "incomplete", "failed":
		case "queued", "in_progress", "cancelled":
			return nil, NewProtocolViolationError(fmt.Sprintf("openai_responses status %q is outside the stateless synchronous scope", status))
		default:
			return nil, NewProtocolViolationError(fmt.Sprintf("openai_responses has an unknown status %q", status))
		}
	}
	if status == "failed" || errorSeen {
		if status != "" && status != "failed" {
			return nil, NewProtocolViolationError("openai_responses error is only valid for a failed response")
		}
		env := ErrorEnvelope{
			StatusCode: 502,
			Type:       "server_error",
			Code:       "response_failed",
			Message:    "OpenAI Responses generation failed",
		}
		if errorBody != nil {
			parsed, parseErr := decodeOpenAIResponseError(502, errorBody)
			if parseErr != nil {
				return nil, parseErr
			}
			env = parsed
		}
		resp.Error = &env
		resp.FinishReason = FinishError
		return resp, nil
	}
	switch {
	case status == "incomplete" || details.object:
		if details.hasReason && details.reason == "content_filter" {
			resp.FinishReason = FinishContentFilter
		} else {
			resp.FinishReason = FinishLength
		}
	case hasToolCall:
		resp.FinishReason = FinishToolCalls
	default:
		resp.FinishReason = FinishStop
	}
	return resp, nil
}

type openAIResponsesIncompleteDetails struct {
	object    bool
	hasReason bool
	reason    string
}

func parseOpenAIResponsesIncompleteDetails(raw []byte) (openAIResponsesIncompleteDetails, error) {
	var details openAIResponsesIncompleteDetails
	if raw == nil {
		return details, nil
	}
	cur := jsonx.NewCursor(raw)
	if cur.TryConsumeNull() {
		return details, cur.ExpectEOF()
	}
	first, ok := cur.Peek()
	if !ok || first != '{' {
		return details, fmt.Errorf("incomplete_details must be an object or null")
	}
	details.object = true
	reasonFieldSeen := false
	err := cur.ReadObject(func(key []byte) error {
		if string(key) != "reason" {
			return cur.SkipValue()
		}
		if reasonFieldSeen {
			return fmt.Errorf("incomplete_details.reason was provided more than once")
		}
		reasonFieldSeen = true
		if cur.TryConsumeNull() {
			return nil
		}
		reason, readErr := cur.ReadString()
		if readErr == nil {
			details.hasReason = true
			details.reason = reason
		}
		return readErr
	})
	if err == nil {
		err = cur.ExpectEOF()
	}
	return details, err
}

func validateResponsesIncompleteDetails(target Protocol, finish FinishReason, raw []byte) error {
	details, err := parseOpenAIResponsesIncompleteDetails(raw)
	if err != nil {
		return NewProtocolViolationError(fmt.Sprintf("invalid OpenAI Responses incomplete_details: %v", err))
	}
	if !details.object {
		return nil
	}

	wantFinish := FinishLength
	if details.hasReason && details.reason == "content_filter" {
		wantFinish = FinishContentFilter
	}
	if finish != wantFinish {
		return NewProtocolViolationError("OpenAI Responses incomplete_details.reason does not match the response finish reason")
	}
	if target == ProtocolOpenAIResponses || !details.hasReason {
		return nil
	}
	if details.reason == "max_output_tokens" {
		return nil
	}
	if (target == ProtocolOpenAIChat || target == ProtocolAnthropicMessages) && details.reason == "content_filter" {
		return nil
	}
	return NewUnsupportedCapabilityError("OpenAI Responses incomplete reason " + details.reason + " cannot be represented in the target protocol")
}

func decodeOpenAIResponseError(statusCode int, body []byte) (ErrorEnvelope, error) {
	env := ErrorEnvelope{
		StatusCode: statusCode,
		Type:       openAIErrorTypeForStatus(statusCode),
	}
	cur := jsonx.NewCursor(body)
	first, ok := cur.Peek()
	if !ok || first != '{' {
		return ErrorEnvelope{}, NewProtocolViolationError("openai_responses response.error must be an object")
	}
	var messageSeen bool
	var codeSeen bool
	err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "message":
			value, readErr := cur.ReadString()
			if readErr == nil {
				env.Message = value
				messageSeen = true
			}
			return readErr
		case "code":
			value, readErr := cur.ReadString()
			if readErr == nil {
				env.Code = value
				codeSeen = true
			}
			return readErr
		case "type", "param":
			if cur.TryConsumeNull() {
				return nil
			}
			value, readErr := cur.ReadString()
			if readErr != nil {
				return readErr
			}
			if string(key) == "type" {
				env.Type = value
			} else {
				env.Param = value
			}
			return nil
		case "misalignment":
			if cur.TryConsumeNull() {
				return nil
			}
			raw, readErr := cur.ReadRawValue()
			if readErr == nil {
				env.Misalignment = raw
			}
			return readErr
		default:
			return cur.SkipValue()
		}
	})
	if err == nil {
		err = cur.ExpectEOF()
	}
	if err != nil {
		return ErrorEnvelope{}, NewProtocolViolationError(fmt.Sprintf("decode openai_responses response.error: %v", err))
	}
	if !messageSeen || !codeSeen {
		return ErrorEnvelope{}, NewProtocolViolationError("openai_responses response.error requires message and code")
	}
	return env, nil
}

func decodeResponsesUsage(cur *jsonx.Cursor) (Usage, error) {
	var inTok, outTok, cachedTok, cacheWriteTok, reasoningTok uint64
	var totalTok uint64
	var inTokSeen, outTokSeen, totalTokSeen bool
	var cacheWriteSeen bool
	var cacheWriteBreakdown *CacheWriteBreakdown
	err := cur.ReadObject(func(uk []byte) error {
		switch string(uk) {
		case "input_tokens":
			v, e := readUsageTokenCount(cur, "usage.input_tokens")
			inTok = v
			inTokSeen = e == nil
			return e
		case "output_tokens":
			v, e := readUsageTokenCount(cur, "usage.output_tokens")
			outTok = v
			outTokSeen = e == nil
			return e
		case "total_tokens":
			v, e := readUsageTokenCount(cur, "usage.total_tokens")
			totalTok = v
			totalTokSeen = e == nil
			return e
		case "input_tokens_details":
			if cur.TryConsumeNull() {
				return nil
			}
			return cur.ReadObject(func(dk []byte) error {
				switch string(dk) {
				case "cached_tokens":
					v, e := readUsageTokenCount(cur, "usage.input_tokens_details.cached_tokens")
					cachedTok = v
					return e
				case "cache_write_tokens":
					v, e := readUsageTokenCount(cur, "usage.input_tokens_details.cache_write_tokens")
					cacheWriteTok = v
					cacheWriteSeen = e == nil
					return e
				case "cache_write_tokens_details":
					var e error
					cacheWriteBreakdown, e = decodeCacheWriteBreakdown(
						cur, ProtocolOpenAIResponses, "ttl_30m_tokens", "ttl_12h_tokens",
					)
					return e
				default:
					return cur.SkipValue()
				}
			})
		case "output_tokens_details":
			if cur.TryConsumeNull() {
				return nil
			}
			return cur.ReadObject(func(dk []byte) error {
				if string(dk) == "reasoning_tokens" {
					v, e := readUsageTokenCount(cur, "usage.output_tokens_details.reasoning_tokens")
					reasoningTok = v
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
	if !inTokSeen || !outTokSeen || !totalTokSeen {
		return Usage{}, NewProtocolViolationError("OpenAI Responses usage requires input_tokens, output_tokens, and total_tokens")
	}
	if totalTok != inTok+outTok {
		return Usage{}, NewProtocolViolationError("OpenAI Responses total_tokens does not equal input_tokens plus output_tokens")
	}
	if cacheWriteBreakdown != nil {
		breakdownTotal, err := cacheWriteBreakdownTotal(cacheWriteBreakdown)
		if err != nil {
			return Usage{}, err
		}
		if cacheWriteSeen && cacheWriteTok != breakdownTotal {
			return Usage{}, NewProtocolViolationError("OpenAI Responses cache_write_tokens does not match its retention details")
		}
		cacheWriteTok = breakdownTotal
	}
	if cachedTok > inTok || cacheWriteTok > inTok-cachedTok {
		return Usage{}, NewProtocolViolationError("OpenAI Responses cache token details exceed input_tokens")
	}
	if reasoningTok > outTok {
		return Usage{}, NewProtocolViolationError("OpenAI Responses reasoning_tokens exceed output_tokens")
	}
	usage := NormalizeOpenAIUsage(inTok, outTok, cachedTok, cacheWriteTok, reasoningTok)
	usage.CacheWriteBreakdown = cacheWriteBreakdown
	return usage, nil
}

func encodeOpenAIResponsesResponse(resp *Response, dst []byte) ([]byte, error) {
	if err := validateCacheWriteBreakdown(ProtocolOpenAIResponses, resp.Usage); err != nil {
		return nil, err
	}
	if err := validateResponsesAnnotations(resp.Message.Content); err != nil {
		return nil, err
	}
	if err := validateAnthropicStopMetadataForOpenAI(resp.AnthropicStopReason, resp.AnthropicStopSequence, resp.AnthropicStopDetails); err != nil {
		return nil, err
	}
	if hasAnthropicCitations(resp.Message.Content) {
		return nil, NewUnsupportedCapabilityError("Anthropic text citations cannot be represented in openai_responses")
	}
	if hasAnthropicBlockOptions(resp.Message.Content) {
		return nil, NewUnsupportedCapabilityError("Anthropic content-block cache control cannot be represented in openai_responses")
	}
	for _, block := range resp.Message.Content {
		if block.Type == ContentThinking && block.Replay.Source == ThinkingSourceAnthropic {
			return nil, NewInvalidRequestError("Anthropic thinking replay cannot be represented in openai_responses", "messages")
		}
	}
	items := ProjectResponsesOutputItems(resp.Message.Content, "")
	for i := range items {
		if items[i].Kind == ResponsesItemMessage && items[i].Phase == "" {
			items[i].Phase = resp.Message.OpenAIResponsesPhase
		}
	}
	status := "completed"
	incompleteDetails := resp.OpenAIResponsesIncompleteDetails
	switch resp.FinishReason {
	case FinishLength, FinishContentFilter:
		status = "incomplete"
		if resp.FinishReason == FinishContentFilter && len(incompleteDetails) == 0 {
			incompleteDetails = []byte(`{"reason":"content_filter"}`)
		}
	case FinishError:
		status = "failed"
	}

	dst = append(dst, `{"id":`...)
	dst = jsonx.AppendEscapedJSONString(dst, resp.ID)
	dst = append(dst, `,"object":"response","model":`...)
	dst = jsonx.AppendEscapedJSONString(dst, resp.Model)
	dst = append(dst, `,"status":`...)
	dst = jsonx.AppendEscapedJSONString(dst, status)
	if incompleteDetails != nil {
		dst = append(dst, `,"incomplete_details":`...)
		dst = append(dst, incompleteDetails...)
	}
	dst = append(dst, `,"output":[`...)
	for i, item := range items {
		if i > 0 {
			dst = append(dst, ',')
		}
		dst = appendResponsesOutputItemJSON(dst, item)
	}
	dst = append(dst, ']')
	if resp.Usage != nil {
		dst = append(dst, `,"usage":`...)
		dst = appendOpenAIResponsesUsage(dst, *resp.Usage)
	}
	dst = append(dst, '}')
	return dst, nil
}

func validateResponsesAnnotations(blocks []ContentBlock) error {
	for _, block := range blocks {
		if len(block.SubBlocks) > 0 && hasOpenAIResponsesAnnotations(block.SubBlocks) {
			return NewUnsupportedCapabilityError("nested text annotations cannot be represented in OpenAI Responses tool output")
		}
		if block.OpenAIResponsesAnnotations != nil {
			if block.Type != ContentText {
				return NewInvalidRequestError("OpenAI Responses annotations are only valid on output text", "annotations")
			}
			if err := validateResponsesAnnotationArray(block.OpenAIResponsesAnnotations); err != nil {
				return err
			}
		}
		if err := validateResponsesAnnotations(block.SubBlocks); err != nil {
			return err
		}
	}
	return nil
}

func appendOpenAIResponsesUsage(dst []byte, u Usage) []byte {
	inTotal := u.OpenAIPromptTotal()
	dst = append(dst, `{"input_tokens":`...)
	dst = strconv.AppendUint(dst, inTotal, 10)
	dst = append(dst, `,"output_tokens":`...)
	dst = strconv.AppendUint(dst, u.OutputTokens, 10)
	dst = append(dst, `,"total_tokens":`...)
	dst = strconv.AppendUint(dst, inTotal+u.OutputTokens, 10)
	dst = append(dst, `,"input_tokens_details":{"cached_tokens":`...)
	dst = strconv.AppendUint(dst, u.CacheReadTokens, 10)
	dst = append(dst, `,"cache_write_tokens":`...)
	dst = strconv.AppendUint(dst, u.CacheWriteTokens, 10)
	if details := u.CacheWriteBreakdown; details != nil && details.Protocol == ProtocolOpenAIResponses {
		dst = append(dst, `,"cache_write_tokens_details":{"ttl_30m_tokens":`...)
		dst = strconv.AppendUint(dst, details.ShortTTLTokens, 10)
		dst = append(dst, `,"ttl_12h_tokens":`...)
		dst = strconv.AppendUint(dst, details.LongTTLTokens, 10)
		dst = append(dst, '}')
	}
	dst = append(dst, '}')
	dst = append(dst, `,"output_tokens_details":{"reasoning_tokens":`...)
	dst = strconv.AppendUint(dst, u.ReasoningTokens, 10)
	dst = append(dst, '}')
	dst = append(dst, '}')
	return dst
}

// --- Streaming Reader & Writer for openai_responses ---
