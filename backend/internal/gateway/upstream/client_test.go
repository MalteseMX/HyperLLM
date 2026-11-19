package upstream

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestJoinEndpointAndErrorClassification(t *testing.T) {
	if got := JoinEndpoint("https://api.openai.com/v1/", "/chat/completions"); got != "https://api.openai.com/v1/chat/completions" {
		t.Fatalf("JoinEndpoint = %q", got)
	}

	e429 := ClassifyHTTPStatus(http.StatusTooManyRequests, []byte("slow down"))
	if !e429.IsRetryable() || e429.CountsTowardHealth() {
		t.Fatalf("429 should be retryable without tripping health: retry=%v health=%v", e429.IsRetryable(), e429.CountsTowardHealth())
	}

	e503 := ClassifyHTTPStatus(http.StatusServiceUnavailable, []byte("down"))
	if !e503.IsRetryable() || !e503.CountsTowardHealth() {
		t.Fatalf("503 should be retryable and trip health")
	}

	e400 := ClassifyHTTPStatus(http.StatusBadRequest, []byte("bad"))
	if e400.IsRetryable() || e400.CountsTowardHealth() {
		t.Fatalf("400 should neither retry nor trip health")
	}
}

func TestIdleReadTimeoutInterruptsStalledStreamWithoutTotalTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher := w.(http.Flusher)
		w.WriteHeader(http.StatusOK)
		// Send 3 chunks spaced 25ms apart (<45ms idle timeout -> total 75ms > 45ms!), then stall forever.
		for i := 0; i < 3; i++ {
			_, _ = w.Write([]byte("data: ok\n\n"))
			flusher.Flush()
			time.Sleep(25 * time.Millisecond)
		}
		<-r.Context().Done()
	}))
	defer srv.Close()

	client := NewClient(Config{HeaderTimeout: 2 * time.Second, IdleReadTimeout: 45 * time.Millisecond})
	reqCtx, cancelCause := context.WithCancelCause(context.Background())
	defer cancelCause(nil)

	req, _ := http.NewRequestWithContext(reqCtx, http.MethodPost, srv.URL, strings.NewReader("{}"))
	resp, err := client.HTTP.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	chunks := 0
	readErr := ReadWithIdleTimeout(cancelCause, resp.Body, client.IdleReadTimeout, nil, func(_ []byte) error {
		chunks++
		return nil
	})
	if chunks < 3 {
		t.Fatalf("expected active stream to deliver all 3 chunks past total idle limit, got chunks=%d err=%v", chunks, readErr)
	}
	classified := ClassifyTransportError(context.Background(), reqCtx, readErr)
	if classified.Kind != KindTimeout || !errors.Is(context.Cause(reqCtx), ErrIdleReadTimeout) {
		t.Fatalf("expected KindTimeout due to idle stall, got %+v (err=%v)", classified, readErr)
	}
}
