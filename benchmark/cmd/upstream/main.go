package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

type config struct {
	listen                                    string
	inputTokens, outputTokens, tokensPerFrame int
	rate                                      float64
	firstDelay, reportInterval                time.Duration
	maxBody                                   int64
}

type server struct {
	config                                                              config
	active, peak, started, completed, failed, frames, tokens, lateNanos atomic.Int64
}

func main() {
	var c config
	flag.StringVar(&c.listen, "listen", ":9090", "HTTP listen address")
	flag.IntVar(&c.inputTokens, "input-tokens", 100000, "simulated prompt token count in usage")
	flag.IntVar(&c.outputTokens, "output-tokens", 1000, "simulated output token count")
	flag.IntVar(&c.tokensPerFrame, "tokens-per-frame", 5, "simulated tokens per content frame")
	flag.Float64Var(&c.rate, "tokens-per-second", 200, "simulated output tokens per second per stream")
	flag.DurationVar(&c.firstDelay, "first-delay", 0, "delay before output scheduling begins")
	flag.DurationVar(&c.reportInterval, "report-interval", 10*time.Second, "statistics interval")
	flag.Int64Var(&c.maxBody, "max-body-bytes", 16<<20, "maximum request body size")
	flag.Parse()
	if c.inputTokens < 0 || c.outputTokens <= 0 || c.tokensPerFrame <= 0 || c.rate <= 0 || math.IsNaN(c.rate) || math.IsInf(c.rate, 0) || c.firstDelay < 0 || c.reportInterval <= 0 || c.maxBody <= 0 {
		log.Fatal("invalid configuration")
	}
	s := &server{config: c}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", s.handle)
	mux.HandleFunc("/chat/completions", s.handle)
	httpServer := &http.Server{Addr: c.listen, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go s.report(ctx)
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdown)
	}()
	log.Printf("simulated upstream listening on %s", c.listen)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func (s *server) report(ctx context.Context) {
	ticker := time.NewTicker(s.config.reportInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			log.Printf("active=%d peak=%d started=%d completed=%d failed=%d content_frames=%d output_tokens=%d accumulated_lateness_ms=%d", s.active.Load(), s.peak.Load(), s.started.Load(), s.completed.Load(), s.failed.Load(), s.frames.Load(), s.tokens.Load(), s.lateNanos.Load()/int64(time.Millisecond))
		}
	}
}

func (s *server) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var request struct {
		Model         string `json:"model"`
		Stream        bool   `json:"stream"`
		StreamOptions struct {
			IncludeUsage bool `json:"include_usage"`
		} `json:"stream_options"`
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, s.config.maxBody))
	if err != nil || json.Unmarshal(body, &request) != nil || !request.Stream || request.Model == "" {
		http.Error(w, "invalid streaming request", http.StatusBadRequest)
		return
	}
	_, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	active := s.active.Add(1)
	defer s.active.Add(-1)
	for old := s.peak.Load(); active > old && !s.peak.CompareAndSwap(old, active); old = s.peak.Load() {
	}
	id := fmt.Sprintf("chatcmpl-bench-%d", s.started.Add(1))
	created := time.Now().Unix()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	write := func(choices any, usage any) error {
		chunk := map[string]any{"id": id, "object": "chat.completion.chunk", "created": created, "model": request.Model, "choices": choices}
		if usage != nil {
			chunk["usage"] = usage
		}
		data, err := json.Marshal(chunk)
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			return err
		}
		return http.NewResponseController(w).Flush()
	}
	choice := func(delta any, reason any) []any {
		return []any{map[string]any{"index": 0, "delta": delta, "finish_reason": reason}}
	}
	fail := func() { s.failed.Add(1) }
	if err := write(choice(map[string]string{"role": "assistant"}, nil), nil); err != nil {
		fail()
		return
	}
	start := time.Now().Add(s.config.firstDelay)
	for sent := 0; sent < s.config.outputTokens; {
		count := min(s.config.tokensPerFrame, s.config.outputTokens-sent)
		due := start.Add(time.Duration(float64(time.Second) * float64(sent+count) / s.config.rate))
		timer := time.NewTimer(time.Until(due))
		select {
		case <-r.Context().Done():
			timer.Stop()
			fail()
			return
		case <-timer.C:
		}
		if late := time.Since(due); late > 0 {
			s.lateNanos.Add(int64(late))
		}
		if err := write(choice(map[string]string{"content": strings.Repeat("word ", count)}, nil), nil); err != nil {
			fail()
			return
		}
		sent += count
		s.frames.Add(1)
		s.tokens.Add(int64(count))
	}
	if err := write(choice(map[string]string{}, "stop"), nil); err != nil {
		fail()
		return
	}
	if request.StreamOptions.IncludeUsage {
		usage := map[string]int{"prompt_tokens": s.config.inputTokens, "completion_tokens": s.config.outputTokens, "total_tokens": s.config.inputTokens + s.config.outputTokens}
		if err := write([]any{}, usage); err != nil {
			fail()
			return
		}
	}
	if _, err := fmt.Fprint(w, "data: [DONE]\n\n"); err != nil {
		fail()
		return
	}
	if err := http.NewResponseController(w).Flush(); err != nil {
		fail()
		return
	}
	s.completed.Add(1)
}
