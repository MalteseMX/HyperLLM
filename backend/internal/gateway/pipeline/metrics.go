package pipeline

import (
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/protocol"
)

// Metrics records data-plane request, latency, failover, and token counters.
type Metrics struct {
	requestsTotal    *prometheus.CounterVec
	requestDuration  *prometheus.HistogramVec
	ttftSeconds      *prometheus.HistogramVec
	upstreamAttempts *prometheus.CounterVec
	tokensTotal      *prometheus.CounterVec
}

func NewMetrics(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		requestsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "hyperllm_gateway_requests_total",
			Help: "Total number of gateway inference requests partitioned by protocol, model, outcome, and status.",
		}, []string{"inbound_protocol", "model", "outcome", "status_code"}),
		requestDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "hyperllm_gateway_request_duration_seconds",
			Help:    "End-to-end gateway inference request latency.",
			Buckets: prometheus.DefBuckets,
		}, []string{"inbound_protocol", "model", "stream"}),
		ttftSeconds: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "hyperllm_gateway_ttft_seconds",
			Help:    "Upstream time-to-first-token latency.",
			Buckets: prometheus.DefBuckets,
		}, []string{"model", "upstream_protocol"}),
		upstreamAttempts: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "hyperllm_gateway_upstream_attempts_total",
			Help: "Upstream attempt counts by protocol and result.",
		}, []string{"upstream_protocol", "result"}),
		tokensTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "hyperllm_gateway_tokens_total",
			Help: "Token volume forwarded through the gateway.",
		}, []string{"model", "type"}),
	}
	if reg != nil {
		reg.MustRegister(
			m.requestsTotal,
			m.requestDuration,
			m.ttftSeconds,
			m.upstreamAttempts,
			m.tokensTotal,
		)
	}
	return m
}

func (m *Metrics) ObserveAttempt(upProto protocol.Protocol, result string) {
	if m == nil {
		return
	}
	m.upstreamAttempts.WithLabelValues(string(upProto), result).Inc()
}

func (m *Metrics) ObserveTTFT(model string, upProto protocol.Protocol, d time.Duration) {
	if m == nil || d <= 0 {
		return
	}
	m.ttftSeconds.WithLabelValues(model, string(upProto)).Observe(d.Seconds())
}

func (m *Metrics) ObserveCompletion(
	inbound protocol.Protocol,
	model string,
	stream bool,
	outcome domain.RequestOutcome,
	statusCode int,
	duration time.Duration,
	usage domain.TokenUsage,
) {
	if m == nil {
		return
	}
	m.requestsTotal.WithLabelValues(string(inbound), model, string(outcome), strconv.Itoa(statusCode)).Inc()
	m.requestDuration.WithLabelValues(string(inbound), model, strconv.FormatBool(stream)).Observe(duration.Seconds())
	if usage.InputTokens > 0 {
		m.tokensTotal.WithLabelValues(model, "input").Add(float64(usage.InputTokens))
	}
	if usage.OutputTokens > 0 {
		m.tokensTotal.WithLabelValues(model, "output").Add(float64(usage.OutputTokens))
	}
	if usage.CacheReadTokens > 0 {
		m.tokensTotal.WithLabelValues(model, "cache_read").Add(float64(usage.CacheReadTokens))
	}
	if usage.CacheWriteTokens > 0 {
		m.tokensTotal.WithLabelValues(model, "cache_write").Add(float64(usage.CacheWriteTokens))
	}
}
