package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
)

func TestOpenAIResponsesRequestOptionsRoundTrip(t *testing.T) {
	body := []byte(`{"model":"gpt-codex","input":"hello","include":["reasoning.encrypted_content"],"reasoning":{"effort":"high","summary":"auto","context":"current_turn"},"text":{"verbosity":"low","format":{"type":"json_schema","name":"answer","strict":true,"schema":{"type":"object"}}},"service_tier":"priority","prompt_cache_key":"cache-key","prompt_cache_options":{"ttl":"30m"},"client_metadata":{"originator":"codex_cli_rs"},"stream_options":{"include_obfuscation":false},"metadata":{"task":"agent"},"safety_identifier":"user-hash","prompt_cache_retention":"in_memory","truncation":"disabled"}`)
	request, err := DecodeRequest(ProtocolOpenAIResponses, body)
	if err != nil {
		t.Fatal(err)
	}
	if !hasOpenAIResponsesRequestOptions(request.OpenAIResponsesOptions) {
		t.Fatal("OpenAI Responses options were dropped")
	}

	wire, err := EncodeRequest(ProtocolOpenAIResponses, request, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range [][]byte{
		[]byte(`"include":["reasoning.encrypted_content"]`),
		[]byte(`"reasoning":{"effort":"high","summary":"auto","context":"current_turn"}`),
		[]byte(`"text":{"verbosity":"low","format":{"type":"json_schema","name":"answer","strict":true,"schema":{"type":"object"}}}`),
		[]byte(`"service_tier":"priority"`),
		[]byte(`"prompt_cache_key":"cache-key"`),
		[]byte(`"prompt_cache_options":{"ttl":"30m"}`),
		[]byte(`"client_metadata":{"originator":"codex_cli_rs"}`),
		[]byte(`"stream_options":{"include_obfuscation":false}`),
		[]byte(`"metadata":{"task":"agent"}`),
		[]byte(`"safety_identifier":"user-hash"`),
		[]byte(`"prompt_cache_retention":"in_memory"`),
		[]byte(`"truncation":"disabled"`),
	} {
		if !bytes.Contains(wire, raw) {
			t.Fatalf("missing request option %s in %s", raw, wire)
		}
	}

	decoded, err := DecodeRequest(ProtocolOpenAIResponses, wire)
	if err != nil {
		t.Fatal(err)
	}
	if !equalOpenAIResponsesOptions(request.OpenAIResponsesOptions, decoded.OpenAIResponsesOptions) {
		t.Fatalf("Responses option values changed after round trip\nbefore=%+v\nafter=%+v", request.OpenAIResponsesOptions, decoded.OpenAIResponsesOptions)
	}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolAnthropicMessages} {
		if _, err := EncodeRequest(target, request, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s silently accepted Responses-only options, err=%v", target, err)
		}
	}
}

func TestOpenAIResponsesRequestOptionsValidateTopLevelTypes(t *testing.T) {
	for _, field := range []string{
		`"include":"reasoning.encrypted_content"`,
		`"include":[1]`,
		`"reasoning":[]`,
		`"text":true`,
		`"service_tier":false`,
		`"prompt_cache_options":"30m"`,
		`"client_metadata":[]`,
		`"stream_options":false`,
		`"metadata":[]`,
		`"safety_identifier":1`,
		`"prompt_cache_retention":[]`,
		`"truncation":false`,
	} {
		body := []byte(`{"model":"m","input":"hi",` + field + `}`)
		if _, err := DecodeRequest(ProtocolOpenAIResponses, body); !errors.Is(err, ErrInvalidRequest) {
			t.Errorf("accepted invalid option %s, err=%v", field, err)
		}
	}
}

func TestOpenAIResponsesNullOptionsAreUnset(t *testing.T) {
	request, err := DecodeRequest(ProtocolOpenAIResponses, []byte(`{"model":"m","input":"hi","include":null,"reasoning":null}`))
	if err != nil {
		t.Fatal(err)
	}
	if hasOpenAIResponsesRequestOptions(request.OpenAIResponsesOptions) {
		t.Fatalf("null options should have unset semantics: %+v", request.OpenAIResponsesOptions)
	}
	if _, err := EncodeRequest(ProtocolOpenAIChat, request, nil); err != nil {
		t.Fatalf("null options blocked cross-protocol encoding: %v", err)
	}
}

func equalOpenAIResponsesOptions(a, b *OpenAIResponsesRequestOptions) bool {
	if a == nil || b == nil {
		return a == b
	}
	return bytes.Equal(a.Include, b.Include) && bytes.Equal(a.Reasoning, b.Reasoning) &&
		bytes.Equal(a.Text, b.Text) && bytes.Equal(a.ServiceTier, b.ServiceTier) &&
		bytes.Equal(a.PromptCacheKey, b.PromptCacheKey) && bytes.Equal(a.PromptCacheOptions, b.PromptCacheOptions) &&
		bytes.Equal(a.ClientMetadata, b.ClientMetadata) && bytes.Equal(a.StreamOptions, b.StreamOptions) &&
		bytes.Equal(a.Metadata, b.Metadata) && bytes.Equal(a.SafetyIdentifier, b.SafetyIdentifier) &&
		bytes.Equal(a.PromptCacheRetention, b.PromptCacheRetention) && bytes.Equal(a.Truncation, b.Truncation)
}

func FuzzOpenAIResponsesRequestOptionsFieldOrder(f *testing.F) {
	f.Add("codex_cli_rs", uint8(0))
	f.Add("用户\nagent", uint8(1))
	f.Add("<>&", uint8(2))
	f.Fuzz(func(t *testing.T, value string, order uint8) {
		encodedValue, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		clientMetadata := `"client_metadata":{"originator":` + string(encodedValue) + `}`
		reasoning := `"reasoning":{"effort":"high","summary":"auto"}`
		include := `"include":["reasoning.encrypted_content"]`
		fields := []string{include, reasoning, clientMetadata}
		if order%2 == 1 {
			fields = []string{clientMetadata, include, reasoning}
		}
		body := []byte(`{"model":"m","input":"hi",` + fields[0] + `,` + fields[1] + `,` + fields[2] + `}`)
		request, err := DecodeRequest(ProtocolOpenAIResponses, body)
		if err != nil {
			t.Fatal(err)
		}
		wire, err := EncodeRequest(ProtocolOpenAIResponses, request, nil)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := DecodeRequest(ProtocolOpenAIResponses, wire)
		if err != nil {
			t.Fatal(err)
		}
		if !equalOpenAIResponsesOptions(request.OpenAIResponsesOptions, decoded.OpenAIResponsesOptions) {
			t.Fatal("Responses options changed after fuzz round trip")
		}
	})
}
