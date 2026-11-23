package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
)

func TestAnthropicRequestOptionsRoundTrip(t *testing.T) {
	options := []byte(`"output_config" : {"effort":"high","format":{"type":"json_schema","schema":{"type":"object"}}}, "metadata":{"user_id":"opaque-user"}, "thinking":{"type":"adaptive","display":"omitted"}, "cache_control":{"type":"ephemeral","ttl":"1h"}`)
	body := []byte(`{"model":"claude-model","max_tokens":4096,"messages":[{"role":"user","content":"hello"}],` + string(options) + `}`)
	request, err := DecodeRequest(ProtocolAnthropicMessages, body)
	if err != nil {
		t.Fatal(err)
	}
	if request.AnthropicOptions == nil {
		t.Fatal("Anthropic options were dropped")
	}
	encoded, err := EncodeRequest(ProtocolAnthropicMessages, request, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range [][]byte{
		[]byte(`{"effort":"high","format":{"type":"json_schema","schema":{"type":"object"}}}`),
		[]byte(`{"user_id":"opaque-user"}`),
		[]byte(`{"type":"adaptive","display":"omitted"}`),
		[]byte(`{"type":"ephemeral","ttl":"1h"}`),
	} {
		if !bytes.Contains(encoded, raw) {
			t.Fatalf("missing Anthropic option %s in %s", raw, encoded)
		}
	}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
		if _, err := EncodeRequest(target, request, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s silently accepted Anthropic options, err=%v", target, err)
		}
	}
}

func TestAnthropicRequestOptionsRequireObjects(t *testing.T) {
	for _, fieldValue := range []string{`"thinking":true`, `"output_config":[]`, `"metadata":"user"`, `"cache_control":"ephemeral"`} {
		body := []byte(`{"model":"m","max_tokens":10,"messages":[{"role":"user","content":"hi"}],` + fieldValue + `}`)
		if _, err := DecodeRequest(ProtocolAnthropicMessages, body); !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("accepted %s, err=%v", fieldValue, err)
		}
	}
}

func FuzzAnthropicRequestOptions(f *testing.F) {
	for _, seed := range []string{"adaptive", "high effort", "用户\nmetadata", "<&>"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, value string) {
		thinkingValue, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		body := []byte(`{"model":"m","max_tokens":64,"messages":[{"role":"user","content":"hi"}],"thinking":{"type":` + string(thinkingValue) + `},"metadata":{"user_id":` + string(thinkingValue) + `},"output_config":{"effort":` + string(thinkingValue) + `},"cache_control":{"type":"ephemeral","ttl":` + string(thinkingValue) + `}}`)
		request, err := DecodeRequest(ProtocolAnthropicMessages, body)
		if err != nil {
			t.Fatal(err)
		}
		wire, err := EncodeRequest(ProtocolAnthropicMessages, request, nil)
		if err != nil {
			t.Fatal(err)
		}
		roundTrip, err := DecodeRequest(ProtocolAnthropicMessages, wire)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(roundTrip.AnthropicOptions.Thinking, request.AnthropicOptions.Thinking) ||
			!bytes.Equal(roundTrip.AnthropicOptions.Metadata, request.AnthropicOptions.Metadata) ||
			!bytes.Equal(roundTrip.AnthropicOptions.OutputConfig, request.AnthropicOptions.OutputConfig) ||
			!bytes.Equal(roundTrip.AnthropicOptions.CacheControl, request.AnthropicOptions.CacheControl) {
			t.Fatalf("request option round trip changed raw objects")
		}
	})
}
