package protocol

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestOpenAIResponsesFailedResponsePreservesError(t *testing.T) {
	body := []byte(`{"id":"resp_failed","model":"gpt-5","status":"failed","output":[],"error":{"code":"server_error","message":"generation failed","type":"server_error","param":"input"}}`)
	response, err := DecodeResponse(ProtocolOpenAIResponses, body)
	if err != nil {
		t.Fatal(err)
	}
	if response.FinishReason != FinishError || response.Error == nil {
		t.Fatalf("failed response was not represented as an error: %+v", response)
	}
	if response.Error.StatusCode != 502 || response.Error.Type != "server_error" || response.Error.Code != "server_error" ||
		response.Error.Message != "generation failed" || response.Error.Param != "input" {
		t.Fatalf("response error details changed: %+v", response.Error)
	}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses, ProtocolAnthropicMessages} {
		if _, err := EncodeResponse(target, response, nil); !errors.Is(err, ErrProtocolViolation) {
			t.Fatalf("%s encoded a failed response as a successful response: %v", target, err)
		}
	}
}

func TestOpenAIResponsesFailedResponseWithoutErrorUsesFallback(t *testing.T) {
	response, err := DecodeResponse(ProtocolOpenAIResponses, []byte(`{"status":"failed","output":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if response.Error == nil || response.Error.Code != "response_failed" || response.Error.Message == "" {
		t.Fatalf("failed response did not retain a usable fallback error: %+v", response)
	}
}

func TestOpenAIResponsesNullErrorIsUnset(t *testing.T) {
	response, err := DecodeResponse(ProtocolOpenAIResponses, []byte(`{"status":"completed","output":[],"error":null}`))
	if err != nil {
		t.Fatal(err)
	}
	if response.Error != nil || response.FinishReason != FinishStop {
		t.Fatalf("null error changed the completed response state: %+v", response)
	}
}

func TestOpenAIResponsesStatusHandling(t *testing.T) {
	tests := []struct {
		name         string
		body         string
		finishReason FinishReason
		wantError    bool
	}{
		{
			name:         "missing status defaults to completed",
			body:         `{"output":[]}`,
			finishReason: FinishStop,
		},
		{
			name:         "null status defaults to completed",
			body:         `{"status":null,"output":[]}`,
			finishReason: FinishStop,
		},
		{
			name:         "completed",
			body:         `{"status":"completed","output":[]}`,
			finishReason: FinishStop,
		},
		{
			name:         "incomplete",
			body:         `{"status":"incomplete","output":[]}`,
			finishReason: FinishLength,
		},
		{
			name:         "failed",
			body:         `{"status":"failed","output":[]}`,
			finishReason: FinishError,
			wantError:    true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response, err := DecodeResponse(ProtocolOpenAIResponses, []byte(test.body))
			if err != nil {
				t.Fatal(err)
			}
			if response.FinishReason != test.finishReason || (response.Error != nil) != test.wantError {
				t.Fatalf("unexpected status mapping: %+v", response)
			}
		})
	}
}

func TestFinishErrorCannotBeEncodedAsSuccessfulResponse(t *testing.T) {
	response := &Response{
		Message:      Message{Role: RoleAssistant},
		FinishReason: FinishError,
	}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses, ProtocolAnthropicMessages} {
		if _, err := EncodeResponse(target, response, nil); !errors.Is(err, ErrProtocolViolation) {
			t.Errorf("%s encoded finish_reason error as a successful response: %v", target, err)
		}
	}
}

func TestFinishErrorRejectsInconsistentAnthropicStopReason(t *testing.T) {
	response := &Response{
		Message:             Message{Role: RoleAssistant},
		FinishReason:        FinishError,
		AnthropicStopReason: "end_turn",
	}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses, ProtocolAnthropicMessages} {
		if _, err := EncodeResponse(target, response, nil); !errors.Is(err, ErrProtocolViolation) {
			t.Errorf("%s accepted inconsistent finish reason and native stop reason: %v", target, err)
		}
	}
}

func TestOpenAIResponsesRejectsNonterminalCancelledAndUnknownStatuses(t *testing.T) {
	for _, status := range []string{"", "queued", "in_progress", "cancelled", "future_status"} {
		body := []byte(`{"status":"` + status + `","output":[]}`)
		if _, err := DecodeResponse(ProtocolOpenAIResponses, body); !errors.Is(err, ErrProtocolViolation) {
			t.Errorf("accepted unsupported synchronous status %q, err=%v", status, err)
		}
	}
}

func TestOpenAIResponsesErrorRequiresFailedStatusAndRequiredFields(t *testing.T) {
	tests := []string{
		`{"status":"completed","error":{"code":"server_error","message":"generation failed"}}`,
		`{"status":"failed","error":{"code":"server_error"}}`,
		`{"status":"failed","error":{"message":"generation failed"}}`,
		`{"status":"failed","error":"generation failed"}`,
	}
	for _, body := range tests {
		if _, err := DecodeResponse(ProtocolOpenAIResponses, []byte(body)); !errors.Is(err, ErrProtocolViolation) {
			t.Errorf("accepted invalid failed-response error shape %s, err=%v", body, err)
		}
	}
}

func FuzzOpenAIResponsesFailedErrorDetails(f *testing.F) {
	f.Add("server_error", "server_error", "input", "generation failed")
	f.Add("invalid_prompt", "invalid_request_error", "input", "prompt rejected")
	f.Fuzz(func(t *testing.T, code, errorType, param, message string) {
		values := []string{code, errorType, param, message}
		encoded := make([][]byte, len(values))
		want := make([]string, len(values))
		for i, value := range values {
			data, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			encoded[i] = data
			if err := json.Unmarshal(data, &want[i]); err != nil {
				t.Fatal(err)
			}
		}
		body := []byte(`{"status":"failed","error":{"code":` + string(encoded[0]) + `,"type":` + string(encoded[1]) + `,"param":` + string(encoded[2]) + `,"message":` + string(encoded[3]) + `}}`)
		response, err := DecodeResponse(ProtocolOpenAIResponses, body)
		if err != nil {
			t.Fatal(err)
		}
		if response.Error == nil || response.Error.Code != want[0] || response.Error.Type != want[1] ||
			response.Error.Param != want[2] || response.Error.Message != want[3] {
			t.Fatalf("failed response error details changed: %+v", response.Error)
		}
	})
}

func FuzzOpenAIResponsesStatusMapping(f *testing.F) {
	f.Add("completed")
	f.Add("incomplete")
	f.Add("failed")
	f.Add("queued")
	f.Add("cancelled")
	f.Fuzz(func(t *testing.T, status string) {
		encodedStatus, err := json.Marshal(status)
		if err != nil {
			t.Fatal(err)
		}
		body := []byte(`{"status":` + string(encodedStatus) + `,"output":[]}`)
		response, err := DecodeResponse(ProtocolOpenAIResponses, body)
		switch status {
		case "completed":
			if err != nil || response.FinishReason != FinishStop || response.Error != nil {
				t.Fatalf("completed status changed: response=%+v err=%v", response, err)
			}
		case "incomplete":
			if err != nil || response.FinishReason != FinishLength || response.Error != nil {
				t.Fatalf("incomplete status changed: response=%+v err=%v", response, err)
			}
		case "failed":
			if err != nil || response.FinishReason != FinishError || response.Error == nil {
				t.Fatalf("failed status changed: response=%+v err=%v", response, err)
			}
		default:
			if !errors.Is(err, ErrProtocolViolation) {
				t.Fatalf("accepted unsupported status %q: response=%+v err=%v", status, response, err)
			}
		}
	})
}
