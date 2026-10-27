package main

import (
	"bytes"
	"context"
	"flag"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"os/signal"
	"sync"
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
	shards                                    int
	ioUring                                   bool
}

type paddedInt64 struct {
	atomic.Int64
	_ [56]byte
}

type server struct {
	config        config
	templatesOnce sync.Once
	templates     frameTemplates

	active    paddedInt64
	peak      paddedInt64
	started   paddedInt64
	completed paddedInt64
	failed    paddedInt64
	frames    paddedInt64
	tokens    paddedInt64
	lateNanos paddedInt64
	idAlloc   paddedInt64

	requestBuffers sync.Pool
	frameBuffers   sync.Pool
}

func (s *server) ensureTemplates() {
	s.templatesOnce.Do(func() {
		s.templates = newFrameTemplates(s.config)
	})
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
	flag.IntVar(&c.shards, "shards", 0, "event loop shards (0 = GOMAXPROCS)")
	flag.BoolVar(&c.ioUring, "io-uring", true, "use Linux io_uring to batch single-frame sends across connections")
	flag.Parse()
	if c.inputTokens < 0 || c.outputTokens <= 0 || c.tokensPerFrame <= 0 || c.rate <= 0 || math.IsNaN(c.rate) || math.IsInf(c.rate, 0) || c.firstDelay < 0 || c.reportInterval <= 0 || c.maxBody <= 0 || c.shards < 0 {
		log.Fatal("invalid configuration")
	}
	s := &server{config: c}
	s.ensureTemplates()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go s.report(ctx)
	if err := s.serve(ctx); err != nil {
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

// handle implements http.Handler (used by httptest unit tests and non-Linux fallback).
func (s *server) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	s.ensureTemplates()

	buffer, ok := s.requestBuffers.Get().(*bytes.Buffer)
	if !ok {
		buffer = new(bytes.Buffer)
	}
	buffer.Reset()
	_, err := io.Copy(buffer, http.MaxBytesReader(w, r.Body, s.config.maxBody))
	var req streamRequest
	if err == nil {
		req, err = parseStreamRequest(buffer.Bytes())
	}
	buffer.Reset()
	s.requestBuffers.Put(buffer)
	if err != nil || !req.stream || req.model == "" {
		http.Error(w, "invalid streaming request", http.StatusBadRequest)
		return
	}
	_, ok = w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	active := s.active.Add(1)
	defer s.active.Add(-1)
	for old := s.peak.Load(); active > old && !s.peak.CompareAndSwap(old, active); old = s.peak.Load() {
	}

	id := s.started.Add(1)
	created := time.Now().Unix()

	frames, ok := s.frameBuffers.Get().(*streamFrames)
	if !ok {
		frames = new(streamFrames)
	}
	defer s.frameBuffers.Put(frames)
	frames.encodeAll(&s.templates, id, created, req.model, req.includeUsage, false, false)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	controller := http.NewResponseController(w)
	write := func(frame []byte) error {
		if _, err := w.Write(frame); err != nil {
			return err
		}
		return controller.Flush()
	}

	var localFrames, localTokens, localLate int64
	flushLocal := func() {
		if localFrames > 0 {
			s.frames.Add(localFrames)
			s.tokens.Add(localTokens)
		}
		if localLate > 0 {
			s.lateNanos.Add(localLate)
		}
	}
	fail := func() {
		flushLocal()
		s.failed.Add(1)
	}

	if err := write(frames.role); err != nil {
		fail()
		return
	}

	start := time.Now().Add(s.config.firstDelay)
	timer := time.NewTimer(time.Hour)
	if !timer.Stop() {
		<-timer.C
	}
	defer timer.Stop()

	frameTokens := s.templates.frameTokens
	for sent := 0; sent < s.config.outputTokens; {
		count := min(frameTokens, s.config.outputTokens-sent)
		due := start.Add(time.Duration(float64(time.Second) * float64(sent+count) / s.config.rate))
		if wait := time.Until(due); wait > 0 {
			timer.Reset(wait)
			select {
			case <-r.Context().Done():
				fail()
				return
			case <-timer.C:
			}
		} else if r.Context().Err() != nil {
			fail()
			return
		}
		if late := time.Since(due); late > 0 {
			localLate += int64(late)
		}
		frame := frames.content
		if count != frameTokens {
			frame = frames.last
		}
		if err := write(frame); err != nil {
			fail()
			return
		}
		sent += count
		localFrames++
		localTokens += int64(count)
	}

	if err := write(frames.end); err != nil {
		fail()
		return
	}
	if frames.hasUsage {
		if err := write(frames.usage); err != nil {
			fail()
			return
		}
	}
	if err := write(doneSSEFrame); err != nil {
		fail()
		return
	}
	flushLocal()
	s.completed.Add(1)
}
