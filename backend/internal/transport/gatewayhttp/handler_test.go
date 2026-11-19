package gatewayhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/snapshot"
)

type fakePinger struct {
	err error
}

func (f fakePinger) Ping(_ context.Context) error { return f.err }

func TestHandlerHealthzReadyzMetricsAndTracing(t *testing.T) {
	srv := httptest.NewServer(NewHandler())
	defer srv.Close()

	resp, err := srv.Client().Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("X-Request-Id") == "" {
		t.Fatalf("GET /healthz = (%d, x-request-id=%q)", resp.StatusCode, resp.Header.Get("X-Request-Id"))
	}

	rdy, err := srv.Client().Get(srv.URL + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	_ = rdy.Body.Close()
	if rdy.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("unwired GET /readyz = %d, want 503", rdy.StatusCode)
	}

	met, err := srv.Client().Get(srv.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	_ = met.Body.Close()
	if met.StatusCode != http.StatusOK {
		t.Fatalf("GET /metrics = %d, want 200", met.StatusCode)
	}

	store := snapshot.NewStore(nil, nil, nil)
	store.Set(&snapshot.GatewaySnapshot{LoadedAt: time.Now().UTC(), ModelsByName: map[string]*snapshot.DownstreamModelView{}})
	wiredSrv := httptest.NewServer(NewHandler(Dependencies{
		Snapshot: store,
		Redis:    fakePinger{},
	}))
	defer wiredSrv.Close()

	rdyOK, err := wiredSrv.Client().Get(wiredSrv.URL + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	_ = rdyOK.Body.Close()
	if rdyOK.StatusCode != http.StatusOK {
		t.Fatalf("wired GET /readyz = %d, want 200", rdyOK.StatusCode)
	}

	// Verify Redis ping error drops /readyz back to 503.
	brokenSrv := httptest.NewServer(NewHandler(Dependencies{
		Snapshot: store,
		Redis:    fakePinger{err: errors.New("connection refused")},
	}))
	defer brokenSrv.Close()
	rdyDown, err := brokenSrv.Client().Get(brokenSrv.URL + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	_ = rdyDown.Body.Close()
	if rdyDown.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("down redis GET /readyz = %d, want 503", rdyDown.StatusCode)
	}
	_ = strings.Contains("", "")
}
