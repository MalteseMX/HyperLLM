package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func misalignmentErrorBody(misalignment []byte) []byte {
	return []byte(`{"error":{"message":"generation blocked","type":"policy_error","param":null,"code":"misalignment_policy_violation","misalignment":` + string(misalignment) + `}}`)
}

func TestOpenAIResponsesMisalignmentRoundTripsAcrossOpenAIErrors(t *testing.T) {
	misalignment := []byte(`{"detailed_explanation":"The requested action could transfer private data.","error_type":"potentially_unintended_data_transfer","review_target":"review_123","steer":{"message":"Review the transfer and continue if it is intended."}}`)
	for _, source := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
		t.Run(string(source), func(t *testing.T) {
			env := DecodeError(source, 502, misalignmentErrorBody(misalignment))
			if !bytes.Equal(env.Misalignment, misalignment) {
				t.Fatalf("misalignment was not decoded from %s: %s", source, env.Misalignment)
			}
			for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
				status, wire, err := EncodeError(target, env, nil)
				if err != nil || status != 502 {
					t.Fatalf("%s->%s error encoding failed: status=%d err=%v", source, target, status, err)
				}
				back := DecodeError(target, status, wire)
				if !bytes.Equal(back.Misalignment, misalignment) || back.Code != env.Code || back.Message != env.Message {
					t.Fatalf("%s->%s misalignment changed: %+v wire=%s", source, target, back, wire)
				}
			}
			if _, _, err := EncodeError(ProtocolAnthropicMessages, env, nil); !errors.Is(err, ErrUnsupportedCapability) {
				t.Fatalf("Anthropic silently accepted OpenAI misalignment details: %v", err)
			}
		})
	}
}

func TestOpenAIResponsesMisalignmentIsPreservedInFailedResponseAndSSE(t *testing.T) {
	misalignment := []byte(`{"error_type":"potentially_unintended_data_access","detailed_explanation":"blocked","review_target":null,"steer":null}`)
	body := []byte(`{"id":"r_1","model":"m","status":"failed","error":{"code":"misalignment_policy_violation","message":"blocked","type":"policy_error","misalignment":` + string(misalignment) + `}}`)
	response, err := DecodeResponse(ProtocolOpenAIResponses, body)
	if err != nil {
		t.Fatal(err)
	}
	if response.Error == nil || !bytes.Equal(response.Error.Misalignment, misalignment) {
		t.Fatalf("sync Responses error lost misalignment: %#v", response.Error)
	}

	wire := AppendSSENamedFrame(nil, "response.failed", []byte(`{"type":"response.failed","response":{"id":"r_1","status":"failed","error":{"code":"misalignment_policy_violation","message":"blocked","type":"policy_error","misalignment":`+string(misalignment)+`}}}`))
	reader, err := NewStreamReader(ProtocolOpenAIResponses)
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
	if got == nil || !bytes.Equal(got.Misalignment, misalignment) {
		t.Fatalf("SSE Responses error lost misalignment: %+v", got)
	}
	writer, err := NewStreamWriter(ProtocolOpenAIResponses, StreamWriteContext{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := writer.WriteEvent(StreamEvent{Kind: EventError, Error: got}, nil)
	if err != nil || !bytes.Contains(out, []byte(`"misalignment":`+string(misalignment))) {
		t.Fatalf("SSE Responses error changed misalignment: %s err=%v", out, err)
	}
}

func FuzzOpenAIResponsesMisalignmentRoundTrip(f *testing.F) {
	f.Add("explanation", "potentially_unintended_data_access", "review", "continue")
	f.Add("", "future_error_type", "", "")
	f.Fuzz(func(t *testing.T, explanation, errorType, reviewTarget, steerMessage string) {
		values := []string{explanation, errorType, reviewTarget, steerMessage}
		encoded := make([][]byte, len(values))
		for i, value := range values {
			value = strings.ToValidUTF8(value, "\uFFFD")
			var err error
			encoded[i], err = json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
		}
		misalignment := []byte(`{"detailed_explanation":` + string(encoded[0]) + `,"error_type":` + string(encoded[1]) + `,"review_target":` + string(encoded[2]) + `,"steer":{"message":` + string(encoded[3]) + `}}`)
		env := DecodeError(ProtocolOpenAIResponses, 502, misalignmentErrorBody(misalignment))
		if !bytes.Equal(env.Misalignment, misalignment) {
			t.Fatalf("fuzz misalignment decode changed raw JSON: %s", env.Misalignment)
		}
		_, wire, err := EncodeError(ProtocolOpenAIResponses, env, nil)
		if err != nil {
			t.Fatal(err)
		}
		back := DecodeError(ProtocolOpenAIResponses, 502, wire)
		if !bytes.Equal(back.Misalignment, misalignment) {
			t.Fatalf("fuzz misalignment round trip changed raw JSON: %s", wire)
		}
	})
}
