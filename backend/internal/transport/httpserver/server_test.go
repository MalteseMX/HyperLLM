package httpserver

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestServeCancellationStopsActiveRequests(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	requestStarted := make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(requestStarted)
		<-r.Context().Done()
		w.WriteHeader(http.StatusNoContent)
	})
	stopped := make(chan error, 1)
	go func() {
		stopped <- Serve(ctx, listener, handler)
	}()
	requestFinished := make(chan error, 1)
	go func() {
		client := &http.Client{Timeout: 3 * time.Second}
		response, requestErr := client.Get("http://" + listener.Addr().String())
		if requestErr == nil {
			requestErr = response.Body.Close()
		}
		requestFinished <- requestErr
	}()

	select {
	case <-requestStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("request did not reach handler")
	}
	cancel()

	select {
	case serveErr := <-stopped:
		if serveErr != nil {
			t.Fatal(serveErr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server did not stop after cancellation")
	}
	select {
	case requestErr := <-requestFinished:
		if requestErr != nil {
			t.Fatal(requestErr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("active request did not finish")
	}
}

func TestServeHandlesCancellationBeforeStart(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := Serve(ctx, listener, http.NotFoundHandler()); err != nil {
		t.Fatal(err)
	}
}

func TestServeReportsListenerFailure(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	err = Serve(context.Background(), listener, http.NotFoundHandler())
	if !errors.Is(err, net.ErrClosed) {
		t.Fatalf("error = %v, want closed listener", err)
	}
}

func TestWithRequestIDPreservesFlushing(t *testing.T) {
	handler := WithRequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if RequestID(r.Context()) != "stream-request" {
			t.Error("request ID missing from context")
		}
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Errorf("flush: %v", err)
		}
	}))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("X-Request-Id", "stream-request")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if !response.Flushed || response.Header().Get("X-Request-Id") != "stream-request" {
		t.Fatal("streaming or response request ID was lost")
	}
}
