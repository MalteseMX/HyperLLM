package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStreamRemainderAndUsage(t *testing.T) {
	s := &server{config: config{inputTokens: 12, outputTokens: 7, tokensPerFrame: 5, rate: 1000000, maxBody: 1024}}
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"test","stream":true,"stream_options":{"include_usage":true}}`))
	w := httptest.NewRecorder()
	s.handle(w, req)
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	var chunks []map[string]any
	scan := bufio.NewScanner(w.Body)
	foundDone := false
	for scan.Scan() {
		line := scan.Text()
		if line == "data: [DONE]" {
			foundDone = true
			continue
		}
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var chunk map[string]any
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &chunk); err != nil {
			t.Fatal(err)
		}
		chunks = append(chunks, chunk)
	}
	if !foundDone || len(chunks) != 5 {
		t.Fatalf("done=%v chunks=%d", foundDone, len(chunks))
	}
	for i, want := range []string{"word word word word word ", "word word "} {
		choices := chunks[i+1]["choices"].([]any)
		content := choices[0].(map[string]any)["delta"].(map[string]any)["content"]
		if content != want {
			t.Fatalf("content = %v, want %q", content, want)
		}
	}
	usage := chunks[4]["usage"].(map[string]any)
	if usage["prompt_tokens"] != float64(12) || usage["completion_tokens"] != float64(7) || usage["total_tokens"] != float64(19) {
		t.Fatalf("usage = %v", usage)
	}
	if s.frames.Load() != 2 || s.completed.Load() != 1 || s.active.Load() != 0 {
		t.Fatal("unexpected counters")
	}
}

func TestRejectInvalidRequest(t *testing.T) {
	s := &server{config: config{maxBody: 1024}}
	w := httptest.NewRecorder()
	s.handle(w, httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"test","stream":false}`)))
	if w.Code != 400 {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestCanceledRequestStopsStream(t *testing.T) {
	s := &server{config: config{outputTokens: 10, tokensPerFrame: 5, rate: 1, maxBody: 1024}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"test","stream":true}`)).WithContext(ctx)
	s.handle(httptest.NewRecorder(), req)
	if s.active.Load() != 0 || s.failed.Load() != 1 || s.frames.Load() != 0 {
		t.Fatalf("active=%d failed=%d frames=%d", s.active.Load(), s.failed.Load(), s.frames.Load())
	}
}

func BenchmarkStream(b *testing.B) {
	s := &server{config: config{inputTokens: 100000, outputTokens: 1000, tokensPerFrame: 5, rate: 1e12, maxBody: 1024}}
	body := `{"model":"test","stream":true,"stream_options":{"include_usage":true}}`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
		s.handle(httptest.NewRecorder(), req)
	}
}

func TestReusedRequestBufferAndModelEscaping(t *testing.T) {
	s := &server{config: config{inputTokens: 2, outputTokens: 2, tokensPerFrame: 5, rate: 1000000, maxBody: 1024}}
	for _, model := range []string{"one", `a"b`} {
		body, err := json.Marshal(map[string]any{"model": model, "stream": true})
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		s.handle(w, httptest.NewRequest("POST", "/chat/completions", bytes.NewReader(body)))
		if w.Code != 200 {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		scanner := bufio.NewScanner(w.Body)
		frames := 0
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: {") {
				continue
			}
			var chunk struct {
				Model   string `json:"model"`
				Choices []struct {
					Delta struct {
						Content string `json:"content"`
					} `json:"delta"`
				} `json:"choices"`
			}
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &chunk); err != nil {
				t.Fatal(err)
			}
			if chunk.Model != model {
				t.Fatalf("model=%q want=%q", chunk.Model, model)
			}
			if len(chunk.Choices) > 0 && chunk.Choices[0].Delta.Content != "" {
				frames++
				if chunk.Choices[0].Delta.Content != "word word " {
					t.Fatalf("content=%q", chunk.Choices[0].Delta.Content)
				}
			}
		}
		if frames != 1 {
			t.Fatalf("frames=%d", frames)
		}
	}
	w := httptest.NewRecorder()
	s.handle(w, httptest.NewRequest("POST", "/chat/completions", strings.NewReader(strings.Repeat("x", 1025))))
	if w.Code != 400 {
		t.Fatalf("oversized request status=%d", w.Code)
	}
}
