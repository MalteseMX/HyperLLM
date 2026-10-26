package main

import (
	"bufio"
	"bytes"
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
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

type config struct {
	url, key, model, inputFile                             string
	concurrency, inputTokens, outputTokens, charsPerToken  int
	ramp, warmup, duration, timeout, drain, reportInterval time.Duration
}

type histogram struct{ buckets [64]atomic.Int64 }

func (h *histogram) add(d time.Duration) {
	us := uint64(max(d.Microseconds(), 1))
	index := 0
	for us > 1 && index < len(h.buckets)-1 {
		us >>= 1
		index++
	}
	h.buckets[index].Add(1)
}
func (h *histogram) percentile(p float64) string {
	var total int64
	for i := range h.buckets {
		total += h.buckets[i].Load()
	}
	if total == 0 {
		return "n/a"
	}
	target := int64(math.Ceil(float64(total) * p))
	var seen int64
	for i := range h.buckets {
		seen += h.buckets[i].Load()
		if seen >= target {
			return (time.Duration(uint64(1)<<uint(i)) * time.Microsecond).String()
		}
	}
	return "n/a"
}

type stats struct {
	active, peak, started, completed, failed, frames, bytes, contentTokens atomic.Int64
	firstByte, firstContent, elapsed, frameGap                             histogram
	mu                                                                     sync.Mutex
	errors                                                                 map[string]int64
}

func (s *stats) failure(reason string) {
	s.failed.Add(1)
	s.mu.Lock()
	s.errors[reason]++
	s.mu.Unlock()
}
func (s *stats) print(label string, seconds float64) {
	s.mu.Lock()
	keys := make([]string, 0, len(s.errors))
	for k := range s.errors {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var errors []string
	for _, k := range keys {
		errors = append(errors, fmt.Sprintf("%s=%d", k, s.errors[k]))
	}
	s.mu.Unlock()
	log.Printf("%s active=%d peak=%d started=%d completed=%d failed=%d content_frames=%d output_bytes=%d simulated_tokens=%d completed_per_second=%.2f response_headers_p50/p95/p99=%s/%s/%s first_content_p50/p95/p99=%s/%s/%s duration_p50/p95/p99=%s/%s/%s frame_gap_p50/p95/p99=%s/%s/%s errors=[%s]", label, s.active.Load(), s.peak.Load(), s.started.Load(), s.completed.Load(), s.failed.Load(), s.frames.Load(), s.bytes.Load(), s.contentTokens.Load(), float64(s.completed.Load())/max(seconds, 0.001), s.firstByte.percentile(.5), s.firstByte.percentile(.95), s.firstByte.percentile(.99), s.firstContent.percentile(.5), s.firstContent.percentile(.95), s.firstContent.percentile(.99), s.elapsed.percentile(.5), s.elapsed.percentile(.95), s.elapsed.percentile(.99), s.frameGap.percentile(.5), s.frameGap.percentile(.95), s.frameGap.percentile(.99), strings.Join(errors, ", "))
}

func main() {
	var c config
	flag.StringVar(&c.url, "url", "http://127.0.0.1:8080/v1/messages", "Anthropic Messages endpoint")
	flag.StringVar(&c.key, "api-key", os.Getenv("HYPERLLM_BENCHMARK_API_KEY"), "gateway API key (or HYPERLLM_BENCHMARK_API_KEY)")
	flag.StringVar(&c.model, "model", "benchmark", "gateway model name")
	flag.StringVar(&c.inputFile, "input-file", "", "UTF-8 input sample file")
	flag.IntVar(&c.concurrency, "concurrency", 5000, "target concurrent streams")
	flag.IntVar(&c.inputTokens, "input-tokens", 100000, "simulated input tokens when generating text")
	flag.IntVar(&c.outputTokens, "output-tokens", 1000, "requested and expected simulated output tokens")
	flag.IntVar(&c.charsPerToken, "chars-per-token", 4, "ASCII characters per simulated input token")
	flag.DurationVar(&c.ramp, "ramp", 30*time.Second, "time over which workers start")
	flag.DurationVar(&c.warmup, "warmup", 30*time.Second, "warmup after ramp")
	flag.DurationVar(&c.duration, "duration", 60*time.Second, "measurement duration")
	flag.DurationVar(&c.timeout, "timeout", 120*time.Second, "per-request timeout")
	flag.DurationVar(&c.drain, "drain", 30*time.Second, "maximum wait for in-flight requests after measurement")
	flag.DurationVar(&c.reportInterval, "report-interval", 10*time.Second, "report interval")
	flag.Parse()
	if c.concurrency <= 0 || c.inputTokens <= 0 || c.outputTokens <= 0 || c.charsPerToken <= 0 || c.ramp < 0 || c.warmup < 0 || c.duration <= 0 || c.timeout <= 0 || c.drain < 0 || c.reportInterval <= 0 || c.model == "" {
		log.Fatal("invalid configuration")
	}
	if c.inputTokens > int(^uint(0)>>1)/c.charsPerToken {
		log.Fatal("input size overflow")
	}
	var input string
	if c.inputFile != "" {
		data, err := os.ReadFile(c.inputFile)
		if err != nil {
			log.Fatal(err)
		}
		input = string(data)
	} else {
		input = strings.Repeat("a", c.inputTokens*c.charsPerToken)
	}
	body, err := json.Marshal(map[string]any{"model": c.model, "max_tokens": c.outputTokens, "stream": true, "messages": []any{map[string]string{"role": "user", "content": input}}})
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("input_bytes=%d input_runes=%d configured_simulated_input_tokens=%d request_bytes=%d concurrency=%d", len(input), len([]rune(input)), c.inputTokens, len(body), c.concurrency)
	transport := &http.Transport{MaxIdleConns: c.concurrency, MaxIdleConnsPerHost: c.concurrency, MaxConnsPerHost: c.concurrency, IdleConnTimeout: 90 * time.Second, ForceAttemptHTTP2: false}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	requestsCtx, cancelRequests := context.WithCancel(context.Background())
	defer cancelRequests()
	measurementStart := time.Now().Add(c.ramp + c.warmup)
	measurementEnd := measurementStart.Add(c.duration)
	s := &stats{errors: make(map[string]int64)}
	var workers sync.WaitGroup
	for i := 0; i < c.concurrency; i++ {
		workers.Add(1)
		go func(index int) {
			defer workers.Done()
			delay := time.Duration(int64(c.ramp) * int64(index) / int64(c.concurrency))
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			for ctx.Err() == nil && time.Now().Before(measurementEnd) {
				measured := !time.Now().Before(measurementStart)
				runOne(requestsCtx, client, c, body, s, measured)
				if requestsCtx.Err() != nil {
					return
				}
			}
		}(i)
	}
	go func() {
		ticker := time.NewTicker(c.reportInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				s.print("progress", now.Sub(measurementStart).Seconds())
			}
		}
	}()
	wait := time.NewTimer(time.Until(measurementEnd))
	select {
	case <-ctx.Done():
		wait.Stop()
	case <-wait.C:
	}
	stop()
	done := make(chan struct{})
	go func() { workers.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(c.drain):
		cancelRequests()
		<-done
	}
	s.print("final", min(c.duration.Seconds(), max(0, time.Since(measurementStart).Seconds())))
}

func runOne(parent context.Context, client *http.Client, c config, body []byte, s *stats, measured bool) {
	ctx, cancel := context.WithTimeout(parent, c.timeout)
	defer cancel()
	started := time.Now()
	active := s.active.Add(1)
	defer s.active.Add(-1)
	for old := s.peak.Load(); active > old && !s.peak.CompareAndSwap(old, active); old = s.peak.Load() {
	}
	if measured {
		s.started.Add(1)
	}
	fail := func(reason string) {
		if measured {
			s.failure(reason)
		}
		if parent.Err() == nil {
			time.Sleep(100 * time.Millisecond)
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		fail("request")
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("anthropic-version", "2023-06-01")
	if c.key != "" {
		req.Header.Set("x-api-key", c.key)
	}
	response, err := client.Do(req)
	if err != nil {
		fail("transport_or_timeout")
		return
	}
	defer response.Body.Close()
	if measured {
		s.firstByte.add(time.Since(started))
	}
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		fail(fmt.Sprintf("http_%d", response.StatusCode))
		return
	}
	if !strings.HasPrefix(strings.ToLower(response.Header.Get("Content-Type")), "text/event-stream") {
		fail("content_type")
		return
	}
	result, err := readStream(response.Body, started, s, measured)
	if err != nil {
		fail("invalid_stream")
		return
	}
	if result.text != strings.Repeat("word ", c.outputTokens) {
		fail("output_mismatch")
		return
	}
	if result.outputTokens != c.outputTokens {
		fail("usage_mismatch")
		return
	}
	if measured {
		s.completed.Add(1)
		s.elapsed.add(time.Since(started))
		s.contentTokens.Add(int64(c.outputTokens))
	}
}

type streamResult struct {
	text         string
	outputTokens int
}

func readStream(body io.Reader, started time.Time, s *stats, measured bool) (streamResult, error) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 4096), 2<<20)
	var event string
	var data []string
	var text strings.Builder
	var startedMessage, stoppedMessage, firstContent, blockOpen, messageDelta bool
	outputTokens := -1
	var lastContent time.Time
	process := func() error {
		if len(data) == 0 {
			event = ""
			return nil
		}
		var payload struct {
			Type  string                      `json:"type"`
			Delta struct{ Type, Text string } `json:"delta"`
			Usage struct {
				OutputTokens *int `json:"output_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal([]byte(strings.Join(data, "\n")), &payload); err != nil {
			return err
		}
		if event != "" && event != payload.Type {
			return fmt.Errorf("event type mismatch")
		}
		switch payload.Type {
		case "message_start":
			if startedMessage || stoppedMessage {
				return fmt.Errorf("invalid message start")
			}
			startedMessage = true
		case "content_block_start":
			if !startedMessage || stoppedMessage || blockOpen || messageDelta {
				return fmt.Errorf("invalid block start")
			}
			blockOpen = true
		case "content_block_stop":
			if !blockOpen || stoppedMessage {
				return fmt.Errorf("invalid block stop")
			}
			blockOpen = false
		case "content_block_delta":
			if !startedMessage || stoppedMessage || !blockOpen {
				return fmt.Errorf("invalid content order")
			}
			if payload.Delta.Type == "text_delta" {
				now := time.Now()
				if measured {
					if !firstContent {
						s.firstContent.add(now.Sub(started))
					} else {
						s.frameGap.add(now.Sub(lastContent))
					}
					s.frames.Add(1)
					s.bytes.Add(int64(len(payload.Delta.Text)))
				}
				firstContent = true
				lastContent = now
				text.WriteString(payload.Delta.Text)
			}
		case "message_delta":
			if !startedMessage || stoppedMessage || blockOpen || messageDelta || payload.Usage.OutputTokens == nil {
				return fmt.Errorf("invalid message delta")
			}
			messageDelta = true
			outputTokens = *payload.Usage.OutputTokens
		case "message_stop":
			if !startedMessage || stoppedMessage || blockOpen || !messageDelta {
				return fmt.Errorf("invalid message stop")
			}
			stoppedMessage = true
		case "error":
			return fmt.Errorf("stream error")
		}
		event = ""
		data = data[:0]
		return nil
	}
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if err := process(); err != nil {
				return streamResult{}, err
			}
			continue
		}
		if strings.HasPrefix(line, "event:") {
			event = strings.TrimPrefix(strings.TrimPrefix(line, "event:"), " ")
		}
		if strings.HasPrefix(line, "data:") {
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if err := scanner.Err(); err != nil {
		return streamResult{}, err
	}
	if len(data) > 0 {
		return streamResult{}, fmt.Errorf("unterminated event")
	}
	if !startedMessage || !stoppedMessage {
		return streamResult{}, fmt.Errorf("incomplete stream")
	}
	return streamResult{text: text.String(), outputTokens: outputTokens}, nil
}
