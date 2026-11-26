package protocol

import (
	"fmt"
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
