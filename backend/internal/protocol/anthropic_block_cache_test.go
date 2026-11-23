package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
)

func TestAnthropicBlockCacheControlRoundTrip(t *testing.T) {
	body := []byte(`{"model":"claude-code","max_tokens":512,"system":[{"type":"text","text":"stable system prefix","cache_control":{"type":"ephemeral","ttl":"1h"}},{"type":"text","text":"system suffix"}],"messages":[{"role":"user","content":[{"type":"tool_result","tool_use_id":"call_1","content":[{"type":"text","text":"cached tool result","cache_control":{"type":"ephemeral"}}]},{"type":"text","text":"continue","cache_control":{"type":"ephemeral","ttl":"5m"}}]}]}`)
	request, err := DecodeRequest(ProtocolAnthropicMessages, body)
	if err != nil {
		t.Fatal(err)
	}
	wire, err := EncodeRequest(ProtocolAnthropicMessages, request, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range [][]byte{
		[]byte(`"system":[{"type":"text","text":"stable system prefix","cache_control":{"type":"ephemeral","ttl":"1h"}}`),
		[]byte(`"text":"cached tool result","cache_control":{"type":"ephemeral"}`),
		[]byte(`"text":"continue","cache_control":{"type":"ephemeral","ttl":"5m"}`),
	} {
		if !bytes.Contains(wire, raw) {
			t.Fatalf("missing cached content block %s in %s", raw, wire)
		}
	}
	decoded, err := DecodeRequest(ProtocolAnthropicMessages, wire)
	if err != nil {
		t.Fatal(err)
	}
	if !equalAnthropicCacheBlocks(request.Messages, decoded.Messages) {
		t.Fatal("content-block cache control changed after round trip")
	}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
		if _, err := EncodeRequest(target, request, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s silently dropped cache control, err=%v", target, err)
		}
	}
}

func TestAnthropicBlockCacheControlRequiresObject(t *testing.T) {
	body := []byte(`{"model":"m","max_tokens":10,"messages":[{"role":"user","content":[{"type":"text","text":"hi","cache_control":true}]}]}`)
	if _, err := DecodeRequest(ProtocolAnthropicMessages, body); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("accepted non-object cache_control, err=%v", err)
	}
}

func TestAnthropicResponseBlockCacheControlRoundTrip(t *testing.T) {
	response := &Response{
		ID:    "msg_1",
		Model: "claude-model",
		Message: Message{Role: RoleAssistant, Content: []ContentBlock{{
			Type:                  ContentText,
			Text:                  RawTextFromString("answer"),
			AnthropicCacheControl: []byte(`{"type":"ephemeral","ttl":"5m"}`),
		}}},
		FinishReason: FinishStop,
	}
	wire, err := EncodeResponse(ProtocolAnthropicMessages, response, nil)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeResponse(ProtocolAnthropicMessages, wire)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded.Message.Content[0].AnthropicCacheControl, response.Message.Content[0].AnthropicCacheControl) {
		t.Fatalf("response cache control changed: %s", wire)
	}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
		if _, err := EncodeResponse(target, response, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s silently dropped response cache control, err=%v", target, err)
		}
	}
}

func equalAnthropicCacheBlocks(a, b []Message) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Role != b[i].Role || !equalAnthropicCacheContent(a[i].Content, b[i].Content) {
			return false
		}
	}
	return true
}

func equalAnthropicCacheContent(a, b []ContentBlock) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !bytes.Equal(a[i].AnthropicCacheControl, b[i].AnthropicCacheControl) || !equalAnthropicCacheContent(a[i].SubBlocks, b[i].SubBlocks) {
			return false
		}
	}
	return true
}

func FuzzAnthropicBlockCacheControlRoundTrip(f *testing.F) {
	f.Add("cached input", "5m", uint8(0))
	f.Add("路径\nvalue", "1h", uint8(1))
	f.Add("<>&", "5m", uint8(2))
	f.Fuzz(func(t *testing.T, text, ttl string, order uint8) {
		textJSON, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		ttlJSON, err := json.Marshal(ttl)
		if err != nil {
			t.Fatal(err)
		}
		cacheField := `"cache_control":{"type":"ephemeral","ttl":` + string(ttlJSON) + `}`
		textField := `"text":` + string(textJSON)
		if order%2 == 1 {
			textField, cacheField = cacheField, textField
		}
		body := []byte(`{"model":"m","max_tokens":64,"messages":[{"role":"user","content":[{"type":"text",` + textField + `,` + cacheField + `}]}]}`)
		request, err := DecodeRequest(ProtocolAnthropicMessages, body)
		if err != nil {
			t.Fatal(err)
		}
		wire, err := EncodeRequest(ProtocolAnthropicMessages, request, nil)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := DecodeRequest(ProtocolAnthropicMessages, wire)
		if err != nil {
			t.Fatal(err)
		}
		if !equalAnthropicCacheBlocks(request.Messages, decoded.Messages) {
			t.Fatal("cache control changed after fuzz round trip")
		}
	})
}
