// Package router implements the 5-strategy gateway route selector, lock-free concurrency tokens,
// and 3-state passive circuit breaker.
package router

import (
	"sync"
	"sync/atomic"

	"github.com/google/uuid"
)

// RouteConcurrency tracks active in-flight requests per route with CAS admission limits.
type RouteConcurrency struct {
	counters sync.Map // uuid.UUID -> *atomic.Int32
}

func NewRouteConcurrency() *RouteConcurrency {
	return &RouteConcurrency{}
}

func (c *RouteConcurrency) counterFor(routeID uuid.UUID) *atomic.Int32 {
	if v, ok := c.counters.Load(routeID); ok {
		return v.(*atomic.Int32)
	}
	created := &atomic.Int32{}
	actual, _ := c.counters.LoadOrStore(routeID, created)
	return actual.(*atomic.Int32)
}

// TryAcquire atomically claims one in-flight slot if below maxConcurrency (<= 0 means unlimited).
func (c *RouteConcurrency) TryAcquire(routeID uuid.UUID, maxConcurrency int) bool {
	cnt := c.counterFor(routeID)
	if maxConcurrency <= 0 {
		cnt.Add(1)
		return true
	}
	limit := int32(maxConcurrency)
	for {
		cur := cnt.Load()
		if cur >= limit {
			return false
		}
		if cnt.CompareAndSwap(cur, cur+1) {
			return true
		}
	}
}

// Release releases one in-flight slot cleanly.
func (c *RouteConcurrency) Release(routeID uuid.UUID) {
	cnt := c.counterFor(routeID)
	for {
		cur := cnt.Load()
		if cur <= 0 {
			return
		}
		if cnt.CompareAndSwap(cur, cur-1) {
			return
		}
	}
}

// InFlight returns the current number of active requests on routeID.
func (c *RouteConcurrency) InFlight(routeID uuid.UUID) int32 {
	return c.counterFor(routeID).Load()
}
