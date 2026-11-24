package protocol

import (
	"encoding/json"
	"testing"
)

func TestOpenAIErrorDecodesWrappedAndDirectObjects(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		message string
		typ     string
		param   string
		code    string
	}{
		{
			name:    "wrapped error",
			body:    `{"error":{"message":"request failed","type":"invalid_request_error","param":"input","code":"invalid_prompt"}}`,
			message: "request failed",
			typ:     "invalid_request_error",
			param:   "input",
			code:    "invalid_prompt",
		},
		{
			name:    "direct error object",
			body:    `{"message":"generation failed","type":"server_error","param":null,"code":"inference_failed"}`,
			message: "generation failed",
			typ:     "server_error",
			code:    "inference_failed",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			env := decodeOpenAIError(502, []byte(test.body))
			if env.Message != test.message || env.Type != test.typ || env.Param != test.param || env.Code != test.code {
				t.Fatalf("OpenAI error fields were not preserved: %+v", env)
			}
		})
	}
}

func TestOpenAIStreamReadersPreserveErrorDetails(t *testing.T) {
	tests := []struct {
		name     string
		protocol Protocol
		wire     []byte
	}{
		{
			name:     "chat error envelope",
			protocol: ProtocolOpenAIChat,
			wire:     AppendSSEDataFrame(nil, []byte(`{"error":{"message":"generation failed","type":"server_error","param":"input","code":"inference_failed"}}`)),
		},
		{
			name:     "responses nested response error",
			protocol: ProtocolOpenAIResponses,
			wire:     AppendSSENamedFrame(nil, "response.failed", []byte(`{"type":"response.failed","response":{"id":"r_1","status":"failed","error":{"message":"generation failed","type":"server_error","code":"inference_failed","param":"input"}}}`)),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reader, err := NewStreamReader(test.protocol)
			if err != nil {
				t.Fatal(err)
			}
			var got *ErrorEnvelope
			err = reader.Feed(test.wire, func(event StreamEvent) error {
				if event.Kind == EventError {
					copy := *event.Error
					got = &copy
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if got == nil || got.Message != "generation failed" || got.Type != "server_error" || got.Param != "input" || got.Code != "inference_failed" {
				t.Fatalf("stream error details were lost: %+v", got)
			}
			_, encoded, err := EncodeError(test.protocol, *got, nil)
			if err != nil {
				t.Fatal(err)
			}
			decoded := DecodeError(test.protocol, 502, encoded)
			if decoded.Message != got.Message || decoded.Type != got.Type || decoded.Param != got.Param || decoded.Code != got.Code {
				t.Fatalf("encoded error details changed: got=%+v want=%+v", decoded, got)
			}
		})
	}
}

func FuzzOpenAIErrorDetailsRoundTrip(f *testing.F) {
	f.Add("server_error", "inference_failed", "input", "generation failed")
	f.Add("invalid_request_error", "invalid_prompt", "prompt", "bad input")
	f.Fuzz(func(t *testing.T, errorType, code, param, message string) {
		errorTypeJSON, err := json.Marshal(errorType)
		if err != nil {
			t.Fatal(err)
		}
		codeJSON, err := json.Marshal(code)
		if err != nil {
			t.Fatal(err)
		}
		messageJSON, err := json.Marshal(message)
		if err != nil {
			t.Fatal(err)
		}
		paramJSON, err := json.Marshal(param)
		if err != nil {
			t.Fatal(err)
		}
		var wantType, wantCode, wantParam, wantMessage string
		for _, field := range []struct {
			encoded []byte
			decoded *string
		}{
			{encoded: errorTypeJSON, decoded: &wantType},
			{encoded: codeJSON, decoded: &wantCode},
			{encoded: paramJSON, decoded: &wantParam},
			{encoded: messageJSON, decoded: &wantMessage},
		} {
			if err := json.Unmarshal(field.encoded, field.decoded); err != nil {
				t.Fatal(err)
			}
		}
		body := []byte(`{"message":` + string(messageJSON) + `,"type":` + string(errorTypeJSON) + `,"param":` + string(paramJSON) + `,"code":` + string(codeJSON) + `}`)
		env := decodeOpenAIError(502, body)
		if env.Type != wantType || env.Code != wantCode || env.Param != wantParam || env.Message != wantMessage {
			t.Fatalf("direct error object changed: got=%+v", env)
		}

		failedEvent := []byte(`{"type":"response.failed","sequence_number":1,"response":{"id":"r_1","status":"failed","output":[],"error":` + string(body) + `}}`)
		env = decodeResponsesFailedError(502, failedEvent)
		if env.Type != wantType || env.Code != wantCode || env.Param != wantParam || env.Message != wantMessage {
			t.Fatalf("response.failed error details changed: got=%+v", env)
		}
	})
}
