package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestAnthropicErrorShapeRoundTripsAndProjectsExplicitly(t *testing.T) {
	details := []byte(`{"error_code":"overloaded_region","retry_after_seconds":12,"future_field":{"enabled":true}}`)
	body := []byte(`{"type":"error","error":{"type":"future_error_type","message":"temporarily unavailable","details":` + string(details) + `},"request_id":"req_123"}`)
	env := DecodeError(ProtocolAnthropicMessages, 529, body)
	if env.Type != "future_error_type" || env.Code != "overloaded_region" || env.Message != "temporarily unavailable" || env.RequestID != "req_123" || !bytes.Equal(env.AnthropicDetails, details) {
		t.Fatalf("Anthropic error shape was not preserved: %+v", env)
	}
	status, wire, err := EncodeError(ProtocolAnthropicMessages, env, nil)
	if err != nil || status != 529 {
		t.Fatalf("Anthropic error re-encoding failed: status=%d err=%v", status, err)
	}
	back := DecodeError(ProtocolAnthropicMessages, status, wire)
	if back.Type != env.Type || back.Code != env.Code || back.RequestID != env.RequestID || !bytes.Equal(back.AnthropicDetails, details) {
		t.Fatalf("Anthropic error shape changed after round trip: %+v wire=%s", back, wire)
	}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
		if _, _, err := EncodeError(target, env, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s silently dropped Anthropic error details or request ID: %v", target, err)
		}
	}
}

func TestAnthropicErrorTypeRemainsExtensibleWithoutDetails(t *testing.T) {
	env := DecodeError(ProtocolAnthropicMessages, 400, []byte(`{"type":"future_error_type","error":{"type":"future_error_type","message":"bad request"}}`))
	if env.Type != "future_error_type" || env.Code != "future_error_type" {
		t.Fatalf("unknown Anthropic error type was normalized: %+v", env)
	}
	_, wire, err := EncodeError(ProtocolAnthropicMessages, env, nil)
	if err != nil || !strings.Contains(string(wire), `"type":"future_error_type"`) {
		t.Fatalf("unknown Anthropic error type was not replayed: %s err=%v", wire, err)
	}
}

func TestAnthropicErrorShapeIsPreservedInSSE(t *testing.T) {
	details := []byte(`{"error_code":"invalid_tool_result","field":"tool_result"}`)
	wire := AppendSSENamedFrame(nil, "error", []byte(`{"type":"error","error":{"type":"future_error_type","message":"tool result rejected","details":`+string(details)+`},"request_id":"req_sse"}`))
	reader, err := NewStreamReader(ProtocolAnthropicMessages)
	if err != nil {
		t.Fatal(err)
	}
	var got *ErrorEnvelope
	if err := reader.Feed(wire, func(event StreamEvent) error {
		if event.Kind == EventError && event.Error != nil {
			copy := *event.Error
			got = &copy
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got == nil || got.Type != "future_error_type" || got.Code != "invalid_tool_result" || got.RequestID != "req_sse" || !bytes.Equal(got.AnthropicDetails, details) {
		t.Fatalf("Anthropic SSE error shape was lost: %+v", got)
	}
	writer, err := NewStreamWriter(ProtocolAnthropicMessages, StreamWriteContext{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := writer.WriteEvent(StreamEvent{Kind: EventError, Error: got}, nil)
	if err != nil || !bytes.Contains(out, []byte(`"request_id":"req_sse"`)) || !bytes.Contains(out, []byte(`"details":`+string(details))) {
		t.Fatalf("Anthropic SSE error shape changed: %s err=%v", out, err)
	}
}

func FuzzAnthropicErrorDetailsRoundTrip(f *testing.F) {
	f.Add("future_error_type", "error_code", "message", "request_id")
	f.Add("", "", "", "")
	f.Fuzz(func(t *testing.T, typ, code, message, requestID string) {
		if typ == "" {
			typ = "future_error_type"
		}
		if code == "" {
			code = "error_code"
		}
		if message == "" {
			message = "message"
		}
		typ = strings.ToValidUTF8(typ, "\uFFFD")
		code = strings.ToValidUTF8(code, "\uFFFD")
		message = strings.ToValidUTF8(message, "\uFFFD")
		requestID = strings.ToValidUTF8(requestID, "\uFFFD")
		values := []string{typ, code, message, requestID}
		encoded := make([][]byte, len(values))
		for i, value := range values {
			var err error
			encoded[i], err = json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
		}
		details := []byte(`{"error_code":` + string(encoded[1]) + `,"future":{"message":` + string(encoded[2]) + `}}`)
		body := []byte(`{"type":"error","error":{"type":` + string(encoded[0]) + `,"message":` + string(encoded[2]) + `,"details":` + string(details) + `},"request_id":` + string(encoded[3]) + `}`)
		env := DecodeError(ProtocolAnthropicMessages, 500, body)
		if env.Type != typ || env.Code != code || env.Message != message || env.RequestID != requestID || !bytes.Equal(env.AnthropicDetails, details) {
			t.Fatalf("Anthropic error details changed during decode: %+v", env)
		}
		_, wire, err := EncodeError(ProtocolAnthropicMessages, env, nil)
		if err != nil {
			t.Fatal(err)
		}
		back := DecodeError(ProtocolAnthropicMessages, 500, wire)
		if back.Type != typ || back.Code != code || back.RequestID != requestID || !bytes.Equal(back.AnthropicDetails, details) {
			t.Fatalf("Anthropic error details changed after round trip: %s", wire)
		}
	})
}
