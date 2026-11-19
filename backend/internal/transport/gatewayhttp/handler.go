// Package gatewayhttp exposes the data-plane inference and operational HTTP
// endpoints using only net/http (zero Gin dependency).
package gatewayhttp

import (
	"context"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/pipeline"
	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/snapshot"
	"github.com/MalteseMX/HyperLLM/backend/internal/protocol"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/httpserver"
)

// RedisPinger verifies live Redis connectivity for /readyz.
type RedisPinger interface {
	Ping(ctx context.Context) error
}

// Dependencies configures the gateway HTTP endpoints and /readyz checks.
type Dependencies struct {
	Pipeline *pipeline.Pipeline
	Snapshot *snapshot.Store
	Redis    RedisPinger
	Registry *prometheus.Registry
}

// NewHandler constructs the data-plane HTTP handler using net/http only.
func NewHandler(deps ...Dependencies) http.Handler {
	var d Dependencies
	if len(deps) > 0 {
		d = deps[0]
	}

	registry := d.Registry
	if registry == nil {
		registry = prometheus.NewRegistry()
		registry.MustRegister(
			collectors.NewGoCollector(),
			collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		)
	}

	router := http.NewServeMux()
	router.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	router.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if d.Snapshot == nil || d.Snapshot.Current() == nil || d.Redis == nil {
			http.Error(w, "gateway dependencies not ready", http.StatusServiceUnavailable)
			return
		}
		pingCtx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		if err := d.Redis.Ping(pingCtx); err != nil {
			http.Error(w, "redis not ready", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	router.Handle("GET /metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))

	if d.Pipeline != nil {
		router.HandleFunc("POST "+protocol.ProtocolOpenAIChat.InboundPath(), func(w http.ResponseWriter, r *http.Request) {
			d.Pipeline.ServeHTTP(protocol.ProtocolOpenAIChat, w, r)
		})
		router.HandleFunc("POST "+protocol.ProtocolOpenAIResponses.InboundPath(), func(w http.ResponseWriter, r *http.Request) {
			d.Pipeline.ServeHTTP(protocol.ProtocolOpenAIResponses, w, r)
		})
		router.HandleFunc("POST "+protocol.ProtocolAnthropicMessages.InboundPath(), func(w http.ResponseWriter, r *http.Request) {
			d.Pipeline.ServeHTTP(protocol.ProtocolAnthropicMessages, w, r)
		})
	}

	return httpserver.WithRequestID(router)
}
