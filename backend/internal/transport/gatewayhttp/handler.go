// Package gatewayhttp exposes the data-plane inference and operational HTTP
// endpoints using only net/http (zero Gin dependency).
package gatewayhttp

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/MalteseMX/HyperLLM/backend/internal/transport/httpserver"
)

func NewHandler() http.Handler {
	registry := prometheus.NewRegistry()
	registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	router := http.NewServeMux()
	router.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	router.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		// Redis and the routing snapshot are wired in the gateway implementation.
		http.Error(w, "gateway dependencies are not configured", http.StatusServiceUnavailable)
	})
	router.Handle("GET /metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))

	return httpserver.WithRequestID(router)
}
