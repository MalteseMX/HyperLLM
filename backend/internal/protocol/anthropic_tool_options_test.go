package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
)

func TestAnthropicToolOptionsRoundTripAndRejectOpenAITargets(t *testing.T) {
	body := []byte(`{"model":"claude-code","max_tokens":256,"messages":[{"role":"user","content":"run"}],"tools":[{"cache_control":{"type":"ephemeral","ttl":"1h"},"input_examples":[{"path":"src/main.go","line":3}],"eager_input_streaming":false,"strict":true,"input_schema":{"type":"object","properties":{"path":{"type":"string"}}},"description":"Read a file","name":"read_file","type":"custom"}]}`)
	request, err := DecodeRequest(ProtocolAnthropicMessages, body)
	if err != nil {
		t.Fatal(err)
	}
	if len(request.Tools) != 1 || !hasAnthropicToolOptions(request.Tools[0].AnthropicOptions) {
		t.Fatalf("Anthropic tool options were dropped: %+v", request.Tools)
	}

	wire, err := EncodeRequest(ProtocolAnthropicMessages, request, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range [][]byte{
		[]byte(`"cache_control":{"type":"ephemeral","ttl":"1h"}`),
		[]byte(`"input_examples":[{"path":"src/main.go","line":3}]`),
		[]byte(`"eager_input_streaming":false`),
	} {
		if !bytes.Contains(wire, raw) {
			t.Fatalf("missing tool option %s in %s", raw, wire)
		}
	}
	decoded, err := DecodeRequest(ProtocolAnthropicMessages, wire)
	if err != nil {
		t.Fatal(err)
	}
	if !equalAnthropicToolOptions(request.Tools[0].AnthropicOptions, decoded.Tools[0].AnthropicOptions) {
		t.Fatalf("Anthropic tool options changed after round trip\nbefore=%+v\nafter=%+v", request.Tools[0].AnthropicOptions, decoded.Tools[0].AnthropicOptions)
	}
	for _, target := range []Protocol{ProtocolOpenAIChat, ProtocolOpenAIResponses} {
		if _, err := EncodeRequest(target, request, nil); !errors.Is(err, ErrUnsupportedCapability) {
			t.Fatalf("%s silently dropped Anthropic tool options, err=%v", target, err)
		}
	}
}

func TestAnthropicToolOptionsValidateTypes(t *testing.T) {
	for _, option := range []string{
		`"cache_control":[]`,
		`"input_examples":{}`,
		`"input_examples":["example"]`,
		`"eager_input_streaming":"false"`,
	} {
		body := []byte(`{"model":"m","max_tokens":16,"messages":[{"role":"user","content":"hi"}],"tools":[{"type":"custom","name":"lookup","input_schema":{"type":"object"},` + option + `}]}`)
		if _, err := DecodeRequest(ProtocolAnthropicMessages, body); !errors.Is(err, ErrInvalidRequest) {
			t.Errorf("accepted invalid tool option %s, err=%v", option, err)
		}
	}
}

func TestAnthropicHostedToolOptionsRemainOutOfScope(t *testing.T) {
	for _, option := range []string{`"defer_loading":true`, `"allowed_callers":["direct"]`} {
		body := []byte(`{"model":"m","max_tokens":16,"messages":[{"role":"user","content":"hi"}],"tools":[{"type":"custom","name":"lookup","input_schema":{"type":"object"},` + option + `}]}`)
		if _, err := DecodeRequest(ProtocolAnthropicMessages, body); !errors.Is(err, ErrUnsupportedCapability) {
			t.Errorf("accepted out-of-scope tool option %s, err=%v", option, err)
		}
	}
}

func equalAnthropicToolOptions(a, b *AnthropicToolOptions) bool {
	if a == nil || b == nil {
		return a == b
	}
	return bytes.Equal(a.CacheControl, b.CacheControl) && bytes.Equal(a.InputExamples, b.InputExamples) &&
		bytes.Equal(a.EagerInputStreaming, b.EagerInputStreaming)
}

func FuzzAnthropicToolOptionsFieldOrder(f *testing.F) {
	f.Add("src/main.go", false, uint8(0))
	f.Add("路径/文件", true, uint8(1))
	f.Add("<>&\n", false, uint8(2))
	f.Fuzz(func(t *testing.T, path string, eager bool, order uint8) {
		pathJSON, err := json.Marshal(path)
		if err != nil {
			t.Fatal(err)
		}
		eagerJSON, err := json.Marshal(eager)
		if err != nil {
			t.Fatal(err)
		}
		options := []string{
			`"cache_control":{"type":"ephemeral","ttl":"5m"}`,
			`"input_examples":[{"path":` + string(pathJSON) + `}]`,
			`"eager_input_streaming":` + string(eagerJSON),
		}
		if order%2 == 1 {
			options[0], options[2] = options[2], options[0]
		}
		body := []byte(`{"model":"m","max_tokens":64,"messages":[{"role":"user","content":"hi"}],"tools":[{"name":"lookup","input_schema":{"type":"object"},` + options[0] + `,` + options[1] + `,` + options[2] + `,"type":"custom"}]}`)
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
		if !equalAnthropicToolOptions(request.Tools[0].AnthropicOptions, decoded.Tools[0].AnthropicOptions) {
			t.Fatal("Anthropic tool options changed after fuzz round trip")
		}
	})
}
