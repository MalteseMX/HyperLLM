package protocol

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

// StreamReader incrementally parses upstream SSE chunks into canonical StreamEvents.
type StreamReader interface {
	Feed(chunk []byte, emit func(StreamEvent) error) error
	Finish(emit func(StreamEvent) error) error
}

// StreamWriter serializes canonical StreamEvents into downstream SSE bytes appended to dst.
type StreamWriter interface {
	WriteEvent(ev StreamEvent, dst []byte) ([]byte, error)
}

func DecodeRequest(p Protocol, body []byte) (*Request, error) {
	var req *Request
	var err error
	switch p {
	case ProtocolOpenAIChat:
		req, err = decodeOpenAIChatRequest(body)
	case ProtocolOpenAIResponses:
		req, err = decodeOpenAIResponsesRequest(body)
	case ProtocolAnthropicMessages:
		req, err = decodeAnthropicRequest(body)
	default:
		return nil, NewInvalidRequestError(fmt.Sprintf("unsupported protocol %q", p), "protocol")
	}
	if err != nil {
		return nil, err
	}
	if err := validateStatelessRequest(req); err != nil {
		return nil, err
	}
	return req, nil
}

func EncodeRequest(p Protocol, req *Request, dst []byte) ([]byte, error) {
	if err := validateStatelessRequest(req); err != nil {
		return nil, err
	}
	switch p {
	case ProtocolOpenAIChat:
		return encodeOpenAIChatRequest(req, dst)
	case ProtocolOpenAIResponses:
		return encodeOpenAIResponsesRequest(req, dst)
	case ProtocolAnthropicMessages:
		return encodeAnthropicRequest(req, dst)
	default:
		return nil, NewInvalidRequestError(fmt.Sprintf("unsupported protocol %q", p), "protocol")
	}
}

func validateStatelessRequest(req *Request) error {
	if req == nil {
		return NewInvalidRequestError("request is required", "")
	}
	for _, tool := range req.Tools {
		switch tool.Type {
		case ToolWebSearch, ToolFileSearch, ToolComputerUse, ToolCodeInterpreter:
			return NewUnsupportedCapabilityError("server-hosted tools are outside the stateless conversion scope")
		}
	}
	if req.State.PreviousResponseID != "" {
		return NewUnsupportedCapabilityError("previous_response_id is outside the stateless conversion scope")
	}
	if req.State.Store != nil && *req.State.Store {
		return NewUnsupportedCapabilityError("store=true is outside the stateless conversion scope")
	}
	if req.State.Background != nil && *req.State.Background {
		return NewUnsupportedCapabilityError("background=true is outside the stateless conversion scope")
	}
	return nil
}

func DecodeResponse(p Protocol, body []byte) (*Response, error) {
	switch p {
	case ProtocolOpenAIChat:
		return decodeOpenAIChatResponse(body)
	case ProtocolOpenAIResponses:
		return decodeOpenAIResponsesResponse(body)
	case ProtocolAnthropicMessages:
		return decodeAnthropicResponse(body)
	default:
		return nil, NewProtocolViolationError(fmt.Sprintf("unsupported upstream protocol %q", p))
	}
}

func EncodeResponse(p Protocol, resp *Response, dst []byte) ([]byte, error) {
	if resp != nil && resp.Error != nil {
		return nil, NewProtocolViolationError("cannot encode a failed upstream response as a successful response")
	}
	if resp != nil && resp.FinishReason == FinishError && !hasNativeAnthropicErrorStopReason(resp.FinishReason, resp.AnthropicStopReason) {
		return nil, NewProtocolViolationError("finish_reason error requires an error envelope")
	}
	if resp != nil {
		if err := validateResponsesIncompleteDetails(p, resp.FinishReason, resp.OpenAIResponsesIncompleteDetails); err != nil {
			return nil, err
		}
	}
	switch p {
	case ProtocolOpenAIChat:
		return encodeOpenAIChatResponse(resp, dst)
	case ProtocolOpenAIResponses:
		return encodeOpenAIResponsesResponse(resp, dst)
	case ProtocolAnthropicMessages:
		return encodeAnthropicResponse(resp, dst)
	default:
		return nil, NewInvalidRequestError(fmt.Sprintf("unsupported protocol %q", p), "protocol")
	}
}

func DecodeError(p Protocol, statusCode int, body []byte) ErrorEnvelope {
	switch p {
	case ProtocolAnthropicMessages:
		return decodeAnthropicError(statusCode, body)
	default:
		return decodeOpenAIError(statusCode, body)
	}
}

func EncodeError(p Protocol, env ErrorEnvelope, dst []byte) (int, []byte, error) {
	status := env.StatusCode
	if status < 400 || status > 599 {
		status = 500
	}
	msg := env.Message
	if msg == "" {
		msg = "upstream request failed"
	}

	switch p {
	case ProtocolAnthropicMessages:
		if env.Misalignment != nil {
			return 0, nil, NewUnsupportedCapabilityError("OpenAI misalignment error details cannot be represented in anthropic_messages")
		}
		if env.AnthropicDetails == nil && (env.Param != "" || (env.Code != "" && env.Code != env.Type)) {
			return 0, nil, NewUnsupportedCapabilityError("OpenAI error code or param cannot be represented in anthropic_messages")
		}
		errType := anthropicErrorTypeForStatus(status, env.Type)
		dst = append(dst, `{"type":"error","error":{"type":`...)
		dst = jsonx.AppendEscapedJSONString(dst, errType)
		dst = append(dst, `,"message":`...)
		dst = jsonx.AppendEscapedJSONString(dst, msg)
		if env.AnthropicDetails != nil {
			dst = append(dst, `,"details":`...)
			dst = append(dst, env.AnthropicDetails...)
		}
		if env.RequestID != "" {
			dst = append(dst, '}')
			dst = append(dst, `,"request_id":`...)
			dst = jsonx.AppendEscapedJSONString(dst, env.RequestID)
			dst = append(dst, '}')
		} else {
			dst = append(dst, `}}`...)
		}
		return status, dst, nil
	default:
		if env.AnthropicDetails != nil || env.RequestID != "" {
			return 0, nil, NewUnsupportedCapabilityError("Anthropic error details cannot be represented in an OpenAI error envelope")
		}
		errType := env.Type
		if errType == "" {
			errType = openAIErrorTypeForStatus(status)
		}
		dst = append(dst, `{"error":{"message":`...)
		dst = jsonx.AppendEscapedJSONString(dst, msg)
		dst = append(dst, `,"type":`...)
		dst = jsonx.AppendEscapedJSONString(dst, errType)
		dst = append(dst, `,"param":`...)
		if env.Param == "" {
			dst = append(dst, "null"...)
		} else {
			dst = jsonx.AppendEscapedJSONString(dst, env.Param)
		}
		dst = append(dst, `,"code":`...)
		if env.Code == "" {
			dst = append(dst, "null"...)
		} else {
			dst = jsonx.AppendEscapedJSONString(dst, env.Code)
		}
		if env.Misalignment != nil {
			dst = append(dst, `,"misalignment":`...)
			dst = append(dst, env.Misalignment...)
		}
		dst = append(dst, `}}`...)
		return status, dst, nil
	}
}

func NewStreamReader(p Protocol) (StreamReader, error) {
	switch p {
	case ProtocolOpenAIChat:
		return newOpenAIChatStreamReader(), nil
	case ProtocolOpenAIResponses:
		return newOpenAIResponsesStreamReader(), nil
	case ProtocolAnthropicMessages:
		return newAnthropicStreamReader(), nil
	default:
		return nil, NewProtocolViolationError(fmt.Sprintf("unsupported upstream protocol %q", p))
	}
}

func NewStreamWriter(p Protocol, ctx StreamWriteContext) (StreamWriter, error) {
	switch p {
	case ProtocolOpenAIChat:
		return newOpenAIChatStreamWriter(ctx), nil
	case ProtocolOpenAIResponses:
		return newOpenAIResponsesStreamWriter(ctx), nil
	case ProtocolAnthropicMessages:
		return newAnthropicStreamWriter(ctx), nil
	default:
		return nil, NewInvalidRequestError(fmt.Sprintf("unsupported downstream protocol %q", p), "protocol")
	}
}

func validateStreamCompletion(target Protocol, ev StreamEvent) error {
	if ev.OpenAIResponsesIncompleteDetails != nil && ev.Kind != EventResponseCompleted {
		return NewProtocolViolationError("Responses incomplete_details is only valid on a response completion event")
	}
	if ev.Kind != EventResponseCompleted {
		return nil
	}
	if ev.FinishReason == FinishError && !hasNativeAnthropicErrorStopReason(ev.FinishReason, ev.AnthropicStopReason) {
		return NewProtocolViolationError("stream completion with finish_reason error requires an error event")
	}
	return validateResponsesIncompleteDetails(target, ev.FinishReason, ev.OpenAIResponsesIncompleteDetails)
}

func hasNativeAnthropicErrorStopReason(finish FinishReason, reason string) bool {
	return finish == FinishError && reason != "" && mapAnthropicStopReason(reason) == FinishError
}

func decodeOpenAIError(statusCode int, body []byte) ErrorEnvelope {
	env := ErrorEnvelope{
		StatusCode: statusCode,
		Type:       openAIErrorTypeForStatus(statusCode),
		Message:    strings.TrimSpace(string(body)),
	}
	cur := jsonx.NewCursor(body)
	if err := cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "error":
			return decodeOpenAIErrorFields(&cur, &env)
		case "message", "type", "param", "code", "misalignment":
			return decodeOpenAIErrorField(&cur, &env, string(key))
		}
		return cur.SkipValue()
	}); err != nil {
		return env
	}
	return env
}

func decodeOpenAIErrorFields(cur *jsonx.Cursor, env *ErrorEnvelope) error {
	return cur.ReadObject(func(key []byte) error {
		return decodeOpenAIErrorField(cur, env, string(key))
	})
}

func decodeOpenAIErrorField(cur *jsonx.Cursor, env *ErrorEnvelope, field string) error {
	if field == "misalignment" {
		if cur.TryConsumeNull() {
			return nil
		}
		raw, err := cur.ReadRawValue()
		if err == nil {
			env.Misalignment = raw
		}
		return err
	}
	if field != "message" && cur.TryConsumeNull() {
		return nil
	}
	value, err := cur.ReadString()
	if err != nil {
		return cur.SkipValue()
	}
	switch field {
	case "message":
		env.Message = value
	case "type":
		env.Type = value
	case "param":
		env.Param = value
	case "code":
		env.Code = value
	}
	return nil
}

func decodeAnthropicError(statusCode int, body []byte) ErrorEnvelope {
	env := ErrorEnvelope{
		StatusCode: statusCode,
		Type:       anthropicErrorTypeForStatus(statusCode, ""),
		Message:    strings.TrimSpace(string(body)),
	}
	cur := jsonx.NewCursor(body)
	_ = cur.ReadObject(func(key []byte) error {
		switch string(key) {
		case "request_id":
			if cur.TryConsumeNull() {
				return nil
			}
			v, e := cur.ReadString()
			if e == nil {
				env.RequestID = v
			}
			return e
		case "error":
			return cur.ReadObject(func(ek []byte) error {
				switch string(ek) {
				case "type":
					v, e := cur.ReadString()
					if e == nil {
						env.Type = v
						env.Code = v
					}
					return e
				case "message":
					v, e := cur.ReadString()
					if e == nil {
						env.Message = v
					}
					return e
				case "details":
					if cur.TryConsumeNull() {
						return nil
					}
					raw, e := cur.ReadRawValue()
					if e == nil {
						env.AnthropicDetails = raw
						if code := anthropicErrorCodeFromDetails(raw); code != "" {
							env.Code = code
						}
					}
					return e
				default:
					return cur.SkipValue()
				}
			})
		default:
			return cur.SkipValue()
		}
	})
	return env
}

func anthropicErrorCodeFromDetails(raw []byte) string {
	cur := jsonx.NewCursor(raw)
	first, ok := cur.Peek()
	if !ok || first != '{' {
		return ""
	}
	var code string
	_ = cur.ReadObject(func(key []byte) error {
		if string(key) != "error_code" {
			return cur.SkipValue()
		}
		value, err := cur.ReadString()
		if err == nil {
			code = value
		}
		return err
	})
	return code
}

func openAIErrorTypeForStatus(status int) string {
	switch status {
	case 400, 422:
		return "invalid_request_error"
	case 401:
		return "authentication_error"
	case 403:
		return "permission_error"
	case 429:
		return "rate_limit_error"
	default:
		return "server_error"
	}
}

func anthropicErrorTypeForStatus(status int, existing string) string {
	if existing != "" {
		return existing
	}
	switch status {
	case 400, 422:
		return "invalid_request_error"
	case 401:
		return "authentication_error"
	case 403:
		return "permission_error"
	case 404:
		return "not_found_error"
	case 429:
		return "rate_limit_error"
	case 529:
		return "overloaded_error"
	default:
		return "api_error"
	}
}

// Shared JSON serialization & media URL helpers.

func appendDataURL(dst []byte, m MediaSource) []byte {
	if m.Kind == MediaURL {
		return jsonx.AppendEscapedJSONString(dst, m.URL)
	}
	dst = append(dst, `"data:`...)
	dst = append(dst, m.MIMEType...)
	dst = append(dst, `;base64,`...)
	dst = append(dst, m.Data...)
	dst = append(dst, '"')
	return dst
}

func parseDataOrRemoteURL(u string) MediaSource {
	if strings.HasPrefix(u, "data:") {
		if meta, payload, ok := strings.Cut(u[len("data:"):], ";base64,"); ok && meta != "" {
			return MediaSource{
				Kind:     MediaBase64,
				MIMEType: meta,
				Data:     payload,
			}
		}
	}
	return MediaSource{Kind: MediaURL, URL: u}
}

func appendToolArgumentsJSONString(dst []byte, args []byte) []byte {
	if args == nil {
		return append(dst, `"{}"`...)
	}
	return jsonx.AppendEscapedJSONString(dst, string(args))
}

func parseJSONObjectBytes(raw []byte) ([]byte, error) {
	if raw == nil {
		return []byte(`{}`), nil
	}
	cur := jsonx.NewCursor(raw)
	b, ok := cur.Peek()
	if !ok || b != '{' {
		return nil, NewInvalidRequestError("expected JSON object", "arguments")
	}
	obj, err := cur.ReadRawValue()
	if err != nil {
		return nil, NewInvalidRequestError(fmt.Sprintf("invalid JSON object: %v", err), "arguments")
	}
	if err := cur.ExpectEOF(); err != nil {
		return nil, NewInvalidRequestError(fmt.Sprintf("trailing data in JSON object: %v", err), "arguments")
	}
	return obj, nil
}

func readRawJSONObject(cur *jsonx.Cursor, field string) ([]byte, error) {
	if cur.TryConsumeNull() {
		return nil, nil
	}
	raw, err := cur.ReadRawValue()
	if err != nil {
		return nil, NewInvalidRequestError(fmt.Sprintf("invalid JSON object: %v", err), field)
	}
	objCur := jsonx.NewCursor(raw)
	first, ok := objCur.Peek()
	if !ok || first != '{' {
		return nil, NewInvalidRequestError("expected JSON object", field)
	}
	return raw, nil
}

func appendRawJSONObjectField(dst []byte, comma *bool, name string, raw []byte) ([]byte, error) {
	if raw == nil {
		return dst, nil
	}
	obj, err := parseJSONObjectBytes(raw)
	if err != nil {
		return nil, err
	}
	dst = commaPrefix(dst, comma)
	dst = jsonx.AppendEscapedJSONString(dst, name)
	dst = append(dst, ':')
	dst = append(dst, obj...)
	return dst, nil
}

func appendRawJSONField(dst []byte, comma *bool, name string, raw []byte) ([]byte, error) {
	if raw == nil {
		return dst, nil
	}
	cur := jsonx.NewCursor(raw)
	value, err := cur.ReadRawValue()
	if err != nil {
		return nil, NewInvalidRequestError(fmt.Sprintf("invalid JSON value: %v", err), name)
	}
	if err := cur.ExpectEOF(); err != nil {
		return nil, NewInvalidRequestError(fmt.Sprintf("trailing data in JSON value: %v", err), name)
	}
	dst = commaPrefix(dst, comma)
	dst = jsonx.AppendEscapedJSONString(dst, name)
	dst = append(dst, ':')
	dst = append(dst, value...)
	return dst, nil
}

func hasAnthropicRequestOptions(options *AnthropicRequestOptions) bool {
	return options != nil && (options.CacheControl != nil || options.Thinking != nil || options.Metadata != nil || options.OutputConfig != nil)
}

func hasOpenAIResponsesRequestOptions(options *OpenAIResponsesRequestOptions) bool {
	return options != nil && (options.Include != nil || options.Reasoning != nil || options.Text != nil ||
		options.ServiceTier != nil || options.PromptCacheKey != nil || options.PromptCacheOptions != nil ||
		options.ClientMetadata != nil || options.StreamOptions != nil || options.Metadata != nil ||
		options.SafetyIdentifier != nil || options.PromptCacheRetention != nil || options.Truncation != nil)
}

func hasAnthropicToolOptions(options *AnthropicToolOptions) bool {
	return options != nil && (options.CacheControl != nil || options.InputExamples != nil || options.EagerInputStreaming != nil)
}

func hasAnthropicBlockOptions(blocks []ContentBlock) bool {
	for _, block := range blocks {
		if block.AnthropicCacheControl != nil || hasAnthropicBlockOptions(block.SubBlocks) {
			return true
		}
	}
	return false
}

func hasAnthropicCitations(blocks []ContentBlock) bool {
	for _, block := range blocks {
		if block.AnthropicCitations != nil || hasAnthropicCitations(block.SubBlocks) {
			return true
		}
	}
	return false
}

func hasOpenAIResponsesAnnotations(blocks []ContentBlock) bool {
	for _, block := range blocks {
		if block.OpenAIResponsesAnnotations != nil {
			annotations, err := responsesAnnotationValues(block.OpenAIResponsesAnnotations)
			if err != nil || len(annotations) > 0 {
				return true
			}
		}
		if hasOpenAIResponsesAnnotations(block.SubBlocks) {
			return true
		}
	}
	return false
}

func hasOpenAIResponsesPhase(messages []Message) bool {
	for _, message := range messages {
		if message.OpenAIResponsesPhase != "" {
			return true
		}
		for _, block := range message.Content {
			if block.OpenAIResponsesPhase != "" {
				return true
			}
		}
	}
	return false
}

func validateAnthropicStopMetadataForOpenAI(reason string, sequence *string, details []byte) error {
	switch reason {
	case "", "end_turn", "stop_sequence", "max_tokens", "tool_use", "refusal":
	default:
		return NewUnsupportedCapabilityError("Anthropic stop reason " + reason + " cannot be represented in an OpenAI response")
	}
	if sequence != nil || hasNonNullJSONValue(details) {
		return NewUnsupportedCapabilityError("Anthropic stop sequence metadata cannot be represented in an OpenAI response")
	}
	return nil
}

func hasNonNullJSONValue(raw []byte) bool {
	if raw == nil {
		return false
	}
	cursor := jsonx.NewCursor(raw)
	if !cursor.TryConsumeNull() {
		return true
	}
	return cursor.ExpectEOF() != nil
}

func appendTextOnlyResult(dst []byte, b ContentBlock) []byte {
	if len(b.SubBlocks) == 0 {
		return append(dst, `""`...)
	}
	if len(b.SubBlocks) == 1 && b.SubBlocks[0].Type == ContentText {
		return b.SubBlocks[0].Text.WriteJSONString(dst)
	}
	allText := true
	for _, sub := range b.SubBlocks {
		if sub.Type != ContentText {
			allText = false
			break
		}
	}
	if allText {
		segs := make([]RawText, 0, len(b.SubBlocks))
		for _, sub := range b.SubBlocks {
			segs = append(segs, sub.Text)
		}
		return jsonx.WriteConcatJSONString(dst, segs...)
	}
	var sb strings.Builder
	for _, sub := range b.SubBlocks {
		if sub.Type == ContentText {
			sb.WriteString(sub.Text.String())
		}
	}
	return jsonx.AppendEscapedJSONString(dst, sb.String())
}

func appendOptionalFloatField(dst []byte, comma *bool, name string, val *float64) []byte {
	if val == nil {
		return dst
	}
	if *comma {
		dst = append(dst, ',')
	}
	*comma = true
	dst = append(dst, '"')
	dst = append(dst, name...)
	dst = append(dst, `":`...)
	return strconv.AppendFloat(dst, *val, 'g', -1, 64)
}

func appendOptionalIntField(dst []byte, comma *bool, name string, val *int) []byte {
	if val == nil {
		return dst
	}
	if *comma {
		dst = append(dst, ',')
	}
	*comma = true
	dst = append(dst, '"')
	dst = append(dst, name...)
	dst = append(dst, `":`...)
	return strconv.AppendInt(dst, int64(*val), 10)
}

func appendOptionalBoolField(dst []byte, comma *bool, name string, val *bool) []byte {
	if val == nil {
		return dst
	}
	if *comma {
		dst = append(dst, ',')
	}
	*comma = true
	dst = append(dst, '"')
	dst = append(dst, name...)
	dst = append(dst, `":`...)
	return strconv.AppendBool(dst, *val)
}

func commaPrefix(dst []byte, comma *bool) []byte {
	if *comma {
		return append(dst, ',')
	}
	*comma = true
	return dst
}
