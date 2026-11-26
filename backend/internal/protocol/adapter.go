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
