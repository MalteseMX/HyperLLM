package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReadStream(t *testing.T) {
	stream := "event: message_start\ndata: {\"type\":\"message_start\"}\n\n" +
		"event: content_block_start\ndata: {\"type\":\"content_block_start\"}\n\n" +
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"word \"}}\n\n" +
		"event: content_block_stop\ndata: {\"type\":\"content_block_stop\"}\n\n" +
		"event: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":1}}\n\n" +
		"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"
	s := &stats{errors: make(map[string]int64)}
	result, err := readStream(strings.NewReader(stream), time.Now(), s, true)
	if err != nil || result.text != "word " || s.frames.Load() != 1 {
		t.Fatalf("result=%+v err=%v frames=%d", result, err, s.frames.Load())
	}
}

func TestReadStreamRejectsIncompleteAndErrors(t *testing.T) {
	for _, stream := range []string{
		"event: message_start\ndata: {\"type\":\"message_start\"}\n\n",
		"event: error\ndata: {\"type\":\"error\"}\n\n",
		"event: message_stop\ndata: {\"type\":\"message_start\"}\n\n",
	} {
		if _, err := readStream(strings.NewReader(stream), time.Now(), &stats{}, false); err == nil {
			t.Fatalf("accepted %q", stream)
		}
	}
}

func TestRunOne(t *testing.T) {
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model     string `json:"model"`
			Stream    bool   `json:"stream"`
			MaxTokens int    `json:"max_tokens"`
		}
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "test-key" || r.Header.Get("anthropic-version") != "2023-06-01" {
			t.Error("unexpected endpoint or headers")
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Model != "test" || !request.Stream || request.MaxTokens != 1 {
			t.Errorf("invalid request: %+v, %v", request, err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\"}\n\nevent: content_block_start\ndata: {\"type\":\"content_block_start\"}\n\nevent: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"word \"}}\n\nevent: content_block_stop\ndata: {\"type\":\"content_block_stop\"}\n\nevent: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":1}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
	}))
	defer gateway.Close()
	config := config{url: gateway.URL + "/v1/messages", key: "test-key", outputTokens: 1, timeout: time.Second}
	s := &stats{errors: make(map[string]int64)}
	body := []byte(`{"model":"test","stream":true,"max_tokens":1}`)
	runOne(context.Background(), gateway.Client(), config, body, "word ", s, true)
	if s.completed.Load() != 1 || s.failed.Load() != 0 || s.active.Load() != 0 {
		t.Fatalf("completed=%d failed=%d active=%d", s.completed.Load(), s.failed.Load(), s.active.Load())
	}
	if _, ok := s.decodeTps.percentileValue(0.5); !ok {
		t.Fatal("expected decodeTps sample to be recorded")
	}
}

func TestHistogramPrecision(t *testing.T) {
	cases := []time.Duration{
		25 * time.Millisecond,
		500 * time.Millisecond,
		5 * time.Second,
	}
	for _, want := range cases {
		var h histogram
		h.add(want)
		gotUs, ok := h.percentileValue(0.99)
		if !ok {
			t.Fatalf("missing percentile for %v", want)
		}
		wantUs := float64(want.Microseconds())
		relErr := (float64(gotUs) - wantUs) / wantUs
		if relErr < 0 {
			relErr = -relErr
		}
		if relErr > 0.02 {
			t.Fatalf("want=%v got=%v relErr=%.4f", want, time.Duration(gotUs)*time.Microsecond, relErr)
		}
	}
}
