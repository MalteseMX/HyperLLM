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
