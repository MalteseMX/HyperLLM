package router

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	DefaultFailureThreshold = 3
	DefaultCooldownDuration = 30 * time.Second
)

type circuitState uint8

const (
	stateClosed circuitState = iota
	stateOpen
	stateHalfOpen
)

type routeCircuit struct {
	mu            sync.Mutex
	state         circuitState
	failures      int
	openedAt      time.Time
	probeInFlight bool
}

// RouteHealth implements a per-route 3-state passive circuit breaker
// (Closed -> Open after 3 retryable failures -> HalfOpen single probe after 30s).
type RouteHealth struct {
	threshold int
	cooldown  time.Duration
	now       func() time.Time
	routes    sync.Map // uuid.UUID -> *routeCircuit
}

type HealthOption func(*RouteHealth)

func WithFailureThreshold(n int) HealthOption {
	return func(h *RouteHealth) {
		if n > 0 {
			h.threshold = n
		}
	}
}

func WithCooldown(d time.Duration) HealthOption {
	return func(h *RouteHealth) {
		if d > 0 {
			h.cooldown = d
		}
	}
}

func WithClock(now func() time.Time) HealthOption {
	return func(h *RouteHealth) {
		if now != nil {
			h.now = now
		}
	}
}

func NewRouteHealth(opts ...HealthOption) *RouteHealth {
	h := &RouteHealth{
		threshold: DefaultFailureThreshold,
		cooldown:  DefaultCooldownDuration,
		now:       func() time.Time { return time.Now().UTC() },
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

func (h *RouteHealth) circuit(routeID uuid.UUID) *routeCircuit {
	if v, ok := h.routes.Load(routeID); ok {
		return v.(*routeCircuit)
	}
	created := &routeCircuit{state: stateClosed}
	actual, _ := h.routes.LoadOrStore(routeID, created)
	return actual.(*routeCircuit)
}

// Allow reports whether a request may attempt routeID. In HalfOpen state, only a
// single probe request is admitted until RecordSuccess or RecordFailure completes.
func (h *RouteHealth) Allow(routeID uuid.UUID) bool {
	c := h.circuit(routeID)
	now := h.now()

	c.mu.Lock()
	defer c.mu.Unlock()

	switch c.state {
	case stateClosed:
		return true
	case stateOpen:
		if now.Sub(c.openedAt) < h.cooldown {
			return false
		}
		c.state = stateHalfOpen
		c.probeInFlight = true
		return true
	case stateHalfOpen:
		if c.probeInFlight {
			return false
		}
		c.probeInFlight = true
		return true
	default:
		return true
	}
}

// RecordSuccess transitions HalfOpen -> Closed and resets failure counts.
func (h *RouteHealth) RecordSuccess(routeID uuid.UUID) {
	c := h.circuit(routeID)
	c.mu.Lock()
	c.state = stateClosed
	c.failures = 0
	c.probeInFlight = false
	c.mu.Unlock()
}

// RecordFailure records a retryable upstream infrastructure/5xx/timeout failure.
func (h *RouteHealth) RecordFailure(routeID uuid.UUID) {
	c := h.circuit(routeID)
	now := h.now()

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.state == stateHalfOpen {
		c.state = stateOpen
		c.openedAt = now
		c.probeInFlight = false
		c.failures = h.threshold
		return
	}

	c.failures++
	if c.failures >= h.threshold {
		c.state = stateOpen
		c.openedAt = now
	}
}

// StateString returns "closed", "open", or "half_open" for diagnostics/metrics.
func (h *RouteHealth) StateString(routeID uuid.UUID) string {
	c := h.circuit(routeID)
	c.mu.Lock()
	st := c.state
	c.mu.Unlock()
	switch st {
	case stateOpen:
		return "open"
	case stateHalfOpen:
		return "half_open"
	default:
		return "closed"
	}
}
