package protocol

import (
	"bytes"
	"errors"
	"testing"
)

func TestErrorProjectionMatrixPreservesOrRejectsDetails(t *testing.T) {
	cases := []struct {
		name   string
		source Protocol
		body   []byte
		check  func(t *testing.T, got, want ErrorEnvelope)
	}{
		{
			name:   "openai standard",
			source: ProtocolOpenAIChat,
			body:   []byte(`{"error":{"message":"bad input","type":"invalid_request_error","param":"input","code":"invalid_prompt"}}`),
			check: func(t *testing.T, got, want ErrorEnvelope) {
				if got.Type != want.Type || got.Code != want.Code || got.Param != want.Param || got.Message != want.Message {
					t.Fatalf("OpenAI details changed: got=%+v want=%+v", got, want)
				}
			},
		},
		{
			name:   "openai misalignment",
			source: ProtocolOpenAIResponses,
			body:   []byte(`{"error":{"message":"blocked","type":"policy_error","code":"misalignment_policy_violation","misalignment":{"error_type":"future_policy","review_target":"review_1"}}}`),
			check: func(t *testing.T, got, want ErrorEnvelope) {
				if !bytes.Equal(got.Misalignment, want.Misalignment) || got.Code != want.Code || got.Message != want.Message {
					t.Fatalf("misalignment details changed: got=%+v want=%+v", got, want)
				}
			},
		},
		{
			name:   "anthropic details",
			source: ProtocolAnthropicMessages,
			body:   []byte(`{"type":"error","error":{"type":"future_error","message":"temporary","details":{"error_code":"future_code","retry_after_seconds":3}},"request_id":"req_1"}`),
			check: func(t *testing.T, got, want ErrorEnvelope) {
				if got.Type != want.Type || got.Code != want.Code || got.RequestID != want.RequestID || !bytes.Equal(got.AnthropicDetails, want.AnthropicDetails) {
					t.Fatalf("Anthropic details changed: got=%+v want=%+v", got, want)
				}
			},
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			want := DecodeError(test.source, 422, test.body)
			for _, target := range allProtocols {
				status, wire, err := EncodeError(target, want, nil)
				unsupported := test.source == ProtocolAnthropicMessages && target != ProtocolAnthropicMessages ||
					(test.source != ProtocolAnthropicMessages && target == ProtocolAnthropicMessages)
				if unsupported {
					if !errors.Is(err, ErrUnsupportedCapability) {
						t.Fatalf("%s -> %s silently projected an unrepresentable error: status=%d err=%v wire=%s", test.source, target, status, err, wire)
					}
					continue
				}
				if err != nil || status != 422 {
					t.Fatalf("%s -> %s error projection failed: status=%d err=%v", test.source, target, status, err)
				}
				got := DecodeError(target, status, wire)
				test.check(t, got, want)
			}
		})
	}
}

func FuzzErrorProjectionMatrix(f *testing.F) {
	f.Add("invalid_request_error", "invalid_prompt", "input", "bad input")
	f.Add("server_error", "", "", "temporary")
	f.Fuzz(func(t *testing.T, typ, code, param, message string) {
		if typ == "" {
			typ = "server_error"
		}
		body := []byte(`{"error":{"message":` + string(jsonMarshalString(message)) + `,"type":` + string(jsonMarshalString(typ)) + `,"param":` + string(jsonMarshalString(param)) + `,"code":` + string(jsonMarshalString(code)) + `}}`)
		env := DecodeError(ProtocolOpenAIChat, 422, body)
		for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
			status, wire, err := EncodeError(target, env, nil)
			if err != nil || status != 422 {
				t.Fatalf("OpenAI error failed to project to %s: status=%d err=%v", target, status, err)
			}
			back := DecodeError(target, status, wire)
			wantMessage := env.Message
			if wantMessage == "" {
				wantMessage = "upstream request failed"
			}
			if back.Type != env.Type || back.Code != env.Code || back.Param != env.Param || back.Message != wantMessage {
				t.Fatalf("OpenAI error changed on %s: got=%+v want=%+v", target, back, env)
			}
		}
		_, _, err := EncodeError(ProtocolAnthropicMessages, env, nil)
		if (env.Param != "" || (env.Code != "" && env.Code != env.Type)) && !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("unrepresentable OpenAI error accepted by Anthropic: err=%v", err)
		}
	})
}
