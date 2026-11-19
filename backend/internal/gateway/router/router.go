package router

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/snapshot"
	"github.com/MalteseMX/HyperLLM/backend/internal/protocol"
)

// RouteLatency maintains lock-free EWMA first-byte latency in microseconds (alpha = 0.2).
type RouteLatency struct {
	ewma sync.Map // uuid.UUID -> *atomic.Int64
}

func NewRouteLatency() *RouteLatency {
	return &RouteLatency{}
}

func (l *RouteLatency) entry(routeID uuid.UUID) *atomic.Int64 {
	if v, ok := l.ewma.Load(routeID); ok {
		return v.(*atomic.Int64)
	}
	created := &atomic.Int64{}
	actual, _ := l.ewma.LoadOrStore(routeID, created)
	return actual.(*atomic.Int64)
}

func (l *RouteLatency) ObserveTTFT(routeID uuid.UUID, d time.Duration) {
	sample := d.Microseconds()
	if sample <= 0 {
		sample = 1
	}
	cell := l.entry(routeID)
	for {
		old := cell.Load()
		var next int64
		if old <= 0 {
			next = sample
		} else {
			next = (old*4 + sample) / 5
		}
		if cell.CompareAndSwap(old, next) {
			return
		}
	}
}

func (l *RouteLatency) EWMAMicros(routeID uuid.UUID) int64 {
	return l.entry(routeID).Load()
}

// ComputeStickySeed hashes tenant, model, and prompt prefix (<=4096 bytes) via FNV-1a 64-bit.
func ComputeStickySeed(workspaceID uuid.UUID, modelName string, firstSystem, firstUser []byte) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	var h uint64 = offset64
	mix := func(b []byte) {
		for _, v := range b {
			h ^= uint64(v)
			h *= prime64
		}
		h ^= 0xff
		h *= prime64
	}
	mix(workspaceID[:])
	mix([]byte(modelName))
	if len(firstSystem) > 4096 {
		firstSystem = firstSystem[:4096]
	}
	if len(firstUser) > 4096 {
		firstUser = firstUser[:4096]
	}
	mix(firstSystem)
	mix(firstUser)
	return h
}

// SelectedRoute wraps the chosen CandidateRoute and single-release concurrency guard.
type SelectedRoute struct {
	Model       *snapshot.DownstreamModelView
	Route       *snapshot.CandidateRoute
	concurrency *RouteConcurrency
	releaseOnce sync.Once
}

func (s *SelectedRoute) Release() {
	if s == nil || s.Route == nil || s.concurrency == nil {
		return
	}
	s.releaseOnce.Do(func() {
		s.concurrency.Release(s.Route.RouteID)
	})
}

// SelectInput bundles per-request routing parameters.
type SelectInput struct {
	ModelName  string
	ReqCaps    protocol.CapabilitySet
	EstUsage   domain.TokenUsage
	StickySeed uint64
	Excluded   map[uuid.UUID]bool
}

// Selector schedules upstream routes using snapshot buckets and the configured strategy.
type Selector struct {
	Concurrency *RouteConcurrency
	Health      *RouteHealth
	Latency     *RouteLatency
}

func NewSelector(conc *RouteConcurrency, health *RouteHealth, latency *RouteLatency) *Selector {
	if conc == nil {
		conc = NewRouteConcurrency()
	}
	if health == nil {
		health = NewRouteHealth()
	}
	if latency == nil {
		latency = NewRouteLatency()
	}
	return &Selector{
		Concurrency: conc,
		Health:      health,
		Latency:     latency,
	}
}

func (s *Selector) Select(snap *snapshot.GatewaySnapshot, in SelectInput) (*SelectedRoute, error) {
	if snap == nil {
		return nil, domain.NewError(domain.ErrServiceUnavailable, "routing snapshot not ready")
	}
	model := snap.ModelsByName[in.ModelName]
	if model == nil || !model.HasPrice {
		return nil, domain.NewError(domain.ErrNotFound, "model not found")
	}

	var totalWeighted int
	var anyCapMatch bool
	for _, bucket := range model.PriorityBuckets {
		candidates := make([]*snapshot.CandidateRoute, 0, len(bucket.Routes))
		for _, rt := range bucket.Routes {
			if rt.Weight <= 0 {
				continue
			}
			totalWeighted++
			if !rt.EffectiveCaps.ContainsAll(in.ReqCaps) {
				continue
			}
			anyCapMatch = true
			if in.Excluded[rt.RouteID] || !s.Health.Allow(rt.RouteID) {
				continue
			}
			candidates = append(candidates, rt)
		}

		for len(candidates) > 0 {
			idx := s.pickIndex(model.RoutingStrategy, candidates, in)
			chosen := candidates[idx]
			if s.Concurrency.TryAcquire(chosen.RouteID, chosen.MaxConcurrency) {
				return &SelectedRoute{
					Model:       model,
					Route:       chosen,
					concurrency: s.Concurrency,
				}, nil
			}
			// Route hit concurrency cap; remove it and retry within the same priority bucket.
			candidates = append(candidates[:idx], candidates[idx+1:]...)
		}
	}

	if totalWeighted > 0 && !anyCapMatch {
		return nil, protocol.NewUnsupportedCapabilityError("no active route supports all requested model capabilities")
	}
	return nil, domain.NewError(domain.ErrOverloaded, "no healthy capacity available for requested model")
}

func (s *Selector) pickIndex(strategy domain.RoutingStrategy, cands []*snapshot.CandidateRoute, in SelectInput) int {
	if len(cands) == 1 {
		return 0
	}
	switch strategy {
	case domain.RoutingLeastInflight:
		return s.pickLeastInflight(cands)
	case domain.RoutingLeastLatency:
		return s.pickLeastLatencyP2C(cands)
	case domain.RoutingCostFirst:
		return s.pickCostFirst(cands, in.EstUsage)
	case domain.RoutingStickyCache:
		return pickWeightedHRW(cands, in.StickySeed)
	default:
		return pickWeightedRandom(cands)
	}
}

func pickWeightedRandom(cands []*snapshot.CandidateRoute) int {
	total := 0
	for _, c := range cands {
		total += c.Weight
	}
	if total <= 0 {
		return 0
	}
	target := rand.IntN(total) //nolint:gosec // Non-cryptographic weighted traffic splitting.
	acc := 0
	for i, c := range cands {
		acc += c.Weight
		if target < acc {
			return i
		}
	}
	return len(cands) - 1
}

func (s *Selector) pickLeastInflight(cands []*snapshot.CandidateRoute) int {
	bestRatio := math.Inf(1)
	ties := make([]int, 0, len(cands))
	for i, c := range cands {
		inflight := float64(s.Concurrency.InFlight(c.RouteID))
		ratio := inflight / float64(c.Weight)
		switch {
		case ratio < bestRatio-1e-12:
			bestRatio = ratio
			ties = append(ties[:0], i)
		case math.Abs(ratio-bestRatio) <= 1e-12:
			ties = append(ties, i)
		}
	}
	if len(ties) == 1 {
		return ties[0]
	}
	return ties[rand.IntN(len(ties))] //nolint:gosec // Tie-break random spread across equal empty/idle routes.
}

func (s *Selector) pickLeastLatencyP2C(cands []*snapshot.CandidateRoute) int {
	minSample := int64(math.MaxInt64)
	for _, c := range cands {
		if v := s.Latency.EWMAMicros(c.RouteID); v > 0 && v < minSample {
			minSample = v
		}
	}
	coldEstimate := int64(1)
	if minSample < math.MaxInt64 && minSample > 1 {
		coldEstimate = minSample
	}
	score := func(c *snapshot.CandidateRoute) int64 {
		if v := s.Latency.EWMAMicros(c.RouteID); v > 0 {
			return v
		}
		return coldEstimate
	}

	if len(cands) <= 2 {
		if score(cands[0]) <= score(cands[1]) {
			return 0
		}
		return 1
	}

	a := rand.IntN(len(cands))     //nolint:gosec // Power-of-two-choices random sample.
	b := rand.IntN(len(cands) - 1) //nolint:gosec // Distinct second sample.
	if b >= a {
		b++
	}
	if score(cands[a]) <= score(cands[b]) {
		return a
	}
	return b
}

func (s *Selector) pickCostFirst(cands []*snapshot.CandidateRoute, estUsage domain.TokenUsage) int {
	var bestCost domain.Money
	hasPriced := false
	pricedTies := make([]*snapshot.CandidateRoute, 0, len(cands))
	pricedIdx := make([]int, 0, len(cands))

	for i, c := range cands {
		if c.ProviderCost == nil {
			continue
		}
		cost := domain.CalculateCost(*c.ProviderCost, estUsage)
		if !hasPriced || cost < bestCost {
			hasPriced = true
			bestCost = cost
			pricedTies = append(pricedTies[:0], c)
			pricedIdx = append(pricedIdx[:0], i)
		} else if cost == bestCost {
			pricedTies = append(pricedTies, c)
			pricedIdx = append(pricedIdx, i)
		}
	}
	if hasPriced {
		if len(pricedIdx) == 1 {
			return pricedIdx[0]
		}
		return pricedIdx[pickWeightedRandom(pricedTies)]
	}
	return pickWeightedRandom(cands)
}

func pickWeightedHRW(cands []*snapshot.CandidateRoute, seed uint64) int {
	bestScore := -1.0
	bestIdx := 0
	for i, c := range cands {
		u := unitHash64(seed, c.RouteID)
		score := float64(c.Weight) / -math.Log(u)
		if score > bestScore {
			bestScore = score
			bestIdx = i
		}
	}
	return bestIdx
}

func unitHash64(seed uint64, id uuid.UUID) float64 {
	x := seed ^ binary.LittleEndian.Uint64(id[:8]) ^ binary.LittleEndian.Uint64(id[8:])
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	x = x ^ (x >> 31)
	// Map to (0, 1] strictly positive to avoid log(0) = -Inf.
	return float64((x>>11)|1) / float64(uint64(1)<<53)
}
