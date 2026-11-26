package protocol

import (
	"errors"
	"testing"
)

// These tests exercise the public protocol facade from a caller's perspective.
// They provide a small characterization suite for the file-level refactor and
// keep the protocol entry points tied to their current wire contracts.
func TestRefactorContractRequestAndResponseEntryPoints(t *testing.T) {
	cases := []struct {
		name     string
		protocol Protocol
		request  []byte
		response []byte
	}{
		{
			name:     "openai chat",
			protocol: ProtocolOpenAIChat,
			request:  []byte(`{"model":"m","messages":[{"role":"user","content":"hi"}]}`),
			response: []byte(`{"id":"chatcmpl_1","object":"chat.completion","created":1,"model":"m","choices":[{"index":0,"message":{"role":"assistant","content":"done"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`),
		},
		{
			name:     "openai responses",
			protocol: ProtocolOpenAIResponses,
			request:  []byte(`{"model":"m","input":[{"type":"message","role":"user","content":"hi"}]}`),
			response: []byte(`{"id":"resp_1","object":"response","created_at":1,"status":"completed","model":"m","output":[{"type":"message","id":"msg_1","status":"completed","role":"assistant","content":[{"type":"output_text","text":"done","annotations":[]}]}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`),
		},
		{
			name:     "anthropic messages",
			protocol: ProtocolAnthropicMessages,
			request:  []byte(`{"model":"m","max_tokens":16,"messages":[{"role":"user","content":[{"type":"text","text":"hi"}]}]}`),
			response: []byte(`{"id":"msg_1","type":"message","role":"assistant","model":"m","content":[{"type":"text","text":"done"}],"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":1,"output_tokens":1}}`),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, err := DecodeRequest(tc.protocol, tc.request)
			if err != nil {
				t.Fatalf("DecodeRequest: %v", err)
			}
			encodedRequest, err := EncodeRequest(tc.protocol, req, nil)
			if err != nil {
				t.Fatalf("EncodeRequest: %v", err)
			}
			if _, err := DecodeRequest(tc.protocol, encodedRequest); err != nil {
				t.Fatalf("DecodeRequest after EncodeRequest: %v, body=%s", err, encodedRequest)
			}

			resp, err := DecodeResponse(tc.protocol, tc.response)
			if err != nil {
				t.Fatalf("DecodeResponse: %v", err)
			}
			encodedResponse, err := EncodeResponse(tc.protocol, resp, nil)
			if err != nil {
				t.Fatalf("EncodeResponse: %v", err)
			}
			decodedResponse, err := DecodeResponse(tc.protocol, encodedResponse)
			if err != nil {
				t.Fatalf("DecodeResponse after EncodeResponse: %v, body=%s", err, encodedResponse)
			}
			if decodedResponse.FinishReason != FinishStop {
				t.Fatalf("finish reason changed: got %q", decodedResponse.FinishReason)
			}
			if decodedResponse.Message.Content[0].Text.String() != "done" {
				t.Fatalf("assistant text changed: got %q", decodedResponse.Message.Content[0].Text.String())
			}
		})
	}
}

func TestRefactorContractStreamEntryPoints(t *testing.T) {
	for _, p := range allProtocols {
		t.Run(string(p), func(t *testing.T) {
			reader, err := NewStreamReader(p)
			if err != nil {
				t.Fatalf("NewStreamReader: %v", err)
			}
			completed := 0
			if err := reader.Feed(completionStreamFixture(p), func(event StreamEvent) error {
				if event.Kind == EventResponseCompleted {
					completed++
				}
				return nil
			}); err != nil {
				t.Fatalf("Feed: %v", err)
			}
			if err := reader.Finish(func(event StreamEvent) error {
				if event.Kind == EventResponseCompleted {
					completed++
				}
				return nil
			}); err != nil {
				t.Fatalf("Finish: %v", err)
			}
			if completed != 1 {
				t.Fatalf("completion count changed: got %d", completed)
			}
		})
	}
}

func TestRefactorContractErrorEntryPoints(t *testing.T) {
	openAI := DecodeError(ProtocolOpenAIResponses, 400, []byte(`{"error":{"type":"invalid_request_error","message":"bad input","param":"input","code":"bad_input"}}`))
	if openAI.Message != "bad input" || openAI.Param != "input" || openAI.Code != "bad_input" {
		t.Fatalf("OpenAI error changed: %+v", openAI)
	}
	status, encoded, err := EncodeError(ProtocolOpenAIChat, openAI, nil)
	if err != nil || status != 400 {
		t.Fatalf("EncodeError OpenAI: status=%d err=%v body=%s", status, err, encoded)
	}
	if decoded := DecodeError(ProtocolOpenAIChat, status, encoded); decoded.Message != openAI.Message || decoded.Code != openAI.Code {
		t.Fatalf("OpenAI error round trip changed: got=%+v want=%+v", decoded, openAI)
	}

	anthropic := DecodeError(ProtocolAnthropicMessages, 529, []byte(`{"type":"error","error":{"type":"overloaded_error","message":"busy","details":{"error_code":"overloaded"}},"request_id":"req_1"}`))
	if anthropic.Message != "busy" || anthropic.RequestID != "req_1" || len(anthropic.AnthropicDetails) == 0 {
		t.Fatalf("Anthropic error changed: %+v", anthropic)
	}
	if _, _, err := EncodeError(ProtocolOpenAIResponses, anthropic, nil); !errors.Is(err, ErrUnsupportedCapability) {
		t.Fatalf("expected Anthropic details rejection, got %v", err)
	}
}
