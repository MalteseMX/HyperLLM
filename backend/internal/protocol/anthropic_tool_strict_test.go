package protocol

import (
	"encoding/json"
	"testing"
)

func TestAnthropicToolStrictRoundTripsAcrossProtocols(t *testing.T) {
	for _, fieldOrder := range []string{
		`"strict":true,"name":"lookup","input_schema":{"type":"object"}`,
		`"name":"lookup","input_schema":{"type":"object"},"strict":false,"type":"custom"`,
	} {
		body := []byte(`{"model":"m","max_tokens":100,"messages":[{"role":"user","content":"hi"}],"tools":[{` + fieldOrder + `}]}`)
		request, err := DecodeRequest(ProtocolAnthropicMessages, body)
		if err != nil {
			t.Fatalf("decode %s: %v", fieldOrder, err)
		}
		if len(request.Tools) != 1 || request.Tools[0].Strict == nil {
			t.Fatalf("strict value was dropped for %s: %+v", fieldOrder, request.Tools)
		}
		want := *request.Tools[0].Strict
		for _, target := range allProtocols {
			encoded, err := EncodeRequest(target, request, nil)
			if err != nil {
				t.Fatalf("encode %s: %v", target, err)
			}
			decoded, err := DecodeRequest(target, encoded)
			if err != nil {
				t.Fatalf("decode %s: %v body=%s", target, err, encoded)
			}
			if len(decoded.Tools) != 1 || decoded.Tools[0].Strict == nil || *decoded.Tools[0].Strict != want {
				t.Fatalf("%s strict=%+v, want %t body=%s", target, decoded.Tools, want, encoded)
			}
		}
	}
}

func FuzzAnthropicToolStrictFieldOrder(f *testing.F) {
	f.Add(true, uint8(0))
	f.Add(false, uint8(1))
	f.Fuzz(func(t *testing.T, strict bool, order uint8) {
		strictJSON, err := json.Marshal(strict)
		if err != nil {
			t.Fatal(err)
		}
		tool := `"strict":` + string(strictJSON) + `,"name":"lookup","input_schema":{"type":"object"},"type":"custom"`
		if order%2 == 1 {
			tool = `"type":"custom","input_schema":{"type":"object"},"name":"lookup","strict":` + string(strictJSON)
		}
		body := []byte(`{"model":"m","max_tokens":10,"messages":[{"role":"user","content":"hi"}],"tools":[{` + tool + `}]}`)
		request, err := DecodeRequest(ProtocolAnthropicMessages, body)
		if err != nil {
			t.Fatal(err)
		}
		if request.Tools[0].Strict == nil || *request.Tools[0].Strict != strict {
			t.Fatalf("strict=%+v, want %t", request.Tools[0].Strict, strict)
		}
	})
}
