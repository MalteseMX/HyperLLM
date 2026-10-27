package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestParseStreamRequestEdgeCases(t *testing.T) {
	largeMessages := strings.Repeat("word ", 80000) // 400 KB
	largeJSON := fmt.Sprintf(`{"model":"gpt-bench","messages":[{"role":"user","content":"%s"}],"temperature":0.7,"stream":true,"stream_options":{"include_usage":true,"extra":[1,2,{"a":false,"b":null}]}}`, largeMessages)
	req, err := parseStreamRequest([]byte(largeJSON))
	if err != nil {
		t.Fatalf("large valid json failed: %v", err)
	}
	if req.model != "gpt-bench" || !req.stream || !req.includeUsage {
		t.Fatalf("unexpected parsed req: %+v", req)
	}

	// Escaped model and reversed field order.
	escaped, err := parseStreamRequest([]byte(`{"stream_options":{"include_usage":false},"stream":true,"model":"a\"b\\c\u0021"}`))
	if err != nil {
		t.Fatalf("escaped json failed: %v", err)
	}
	if escaped.model != `a"b\c!` || !escaped.stream || escaped.includeUsage {
		t.Fatalf("unexpected escaped req: %+v", escaped)
	}

	// Null stream_options.
	nullOpt, err := parseStreamRequest([]byte(`{"model":"m","stream":true,"stream_options":null}`))
	if err != nil || nullOpt.includeUsage {
		t.Fatalf("null stream_options: req=%+v err=%v", nullOpt, err)
	}

	invalidCases := []string{
		``,
		`[]`,
		`{"model":"m","stream":true} trailing`,
		`{"model":"m","stream":"yes"}`,
		`{"model":"m","stream":true,}`,
		"{\"model\":\"bad\nctrl\",\"stream\":true}",
		`{"model":"m","stream":true,"x":01}`,
		`{"model":"m","stream":true,"x":"\q"}`,
		`{"model":"m","stream":true,"x":"\u123g"}`,
	}
	for _, tc := range invalidCases {
		if _, err := parseStreamRequest([]byte(tc)); err == nil {
			t.Fatalf("expected error for invalid json %q", tc)
		}
	}
}

func BenchmarkParse400KB(b *testing.B) {
	payload := []byte(fmt.Sprintf(`{"model":"benchmark","messages":[{"role":"user","content":"%s"}],"stream":true,"stream_options":{"include_usage":true}}`, strings.Repeat("a", 400000)))
	b.Run("fast", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(payload)))
		for i := 0; i < b.N; i++ {
			req, err := parseStreamRequest(payload)
			if err != nil || !req.stream || req.model == "" {
				b.Fatal(err)
			}
		}
	})
	b.Run("stdlib", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(payload)))
		for i := 0; i < b.N; i++ {
			var req struct {
				Model         string `json:"model"`
				Stream        bool   `json:"stream"`
				StreamOptions struct {
					IncludeUsage bool `json:"include_usage"`
				} `json:"stream_options"`
			}
			if err := json.Unmarshal(payload, &req); err != nil || !req.Stream || req.Model == "" {
				b.Fatal(err)
			}
		}
	})
}
