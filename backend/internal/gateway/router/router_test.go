package router

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/snapshot"
	"github.com/MalteseMX/HyperLLM/backend/internal/protocol"
)

func testSnapshot(strategy domain.RoutingStrategy, routes ...*snapshot.CandidateRoute) *snapshot.GatewaySnapshot {
	dmID := uuid.New()
	return &snapshot.GatewaySnapshot{
		LoadedAt: time.Now().UTC(),
		ModelsByName: map[string]*snapshot.DownstreamModelView{
			"gpt-5": {
				ID:              dmID,
				Name:            "gpt-5",
				RoutingStrategy: strategy,
				HasPrice:        true,
				Price:           domain.PriceVersion{ID: uuid.New(), Currency: "USD", InputPerMillion: 100_000_000},
				PriorityBuckets: []snapshot.PriorityBucket{{
					Priority: 1,
					Routes:   routes,
				}},
			},
		},
	}
}

func TestCircuitBreakerTransitionsAndSingleHalfOpenProbe(t *testing.T) {
	now := time.Now().UTC()
	var mu sync.Mutex
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		mu.Lock()
		now = now.Add(d)
		mu.Unlock()
	}

	h := NewRouteHealth(WithClock(clock))
	id := uuid.New()

	for i := 0; i < 3; i++ {
		if !h.Allow(id) {
			t.Fatalf("attempt %d should be allowed", i)
		}
		h.RecordFailure(id)
	}
	if h.StateString(id) != "open" || h.Allow(id) {
		t.Fatalf("expected circuit open and rejecting immediately")
	}

	advance(31 * time.Second)
	// First caller gets probe; concurrent second caller is blocked while probe is in flight.
	if !h.Allow(id) {
		t.Fatal("expected single half-open probe admission")
	}
	if h.Allow(id) {
		t.Fatal("second concurrent caller during half-open probe must be rejected")
	}

	// Failed probe re-opens for another 30s.
	h.RecordFailure(id)
	if h.StateString(id) != "open" || h.Allow(id) {
		t.Fatal("failed probe should re-open circuit")
	}

	// Successful probe restores closed state.
	advance(31 * time.Second)
	if !h.Allow(id) {
		t.Fatal("expected probe after second cooldown")
	}
	h.RecordSuccess(id)
	if h.StateString(id) != "closed" || !h.Allow(id) {
		t.Fatal("expected closed circuit after probe success")
	}
}

func TestConcurrencyLimitsAndAll5Strategies(t *testing.T) {
	rA := &snapshot.CandidateRoute{
		RouteID:          uuid.New(),
		Weight:           10,
		MaxConcurrency:   1,
		EffectiveCaps:    protocol.DefaultCapabilities(protocol.ProtocolOpenAIChat),
		UpstreamProtocol: protocol.ProtocolOpenAIChat,
		ProviderCost:     &domain.PriceVersion{InputPerMillion: 500_000_000},
	}
	rB := &snapshot.CandidateRoute{
		RouteID:          uuid.New(),
		Weight:           30,
		MaxConcurrency:   2,
		EffectiveCaps:    protocol.DefaultCapabilities(protocol.ProtocolOpenAIResponses),
		UpstreamProtocol: protocol.ProtocolOpenAIResponses,
		ProviderCost:     &domain.PriceVersion{InputPerMillion: 100_000_000},
	}
	rC := &snapshot.CandidateRoute{
		RouteID:          uuid.New(),
		Weight:           10,
		EffectiveCaps:    protocol.DefaultCapabilities(protocol.ProtocolAnthropicMessages),
		UpstreamProtocol: protocol.ProtocolAnthropicMessages,
	}

	// 1. cost_first picks cheapest priced route rB (100M < 500M) cleanly ahead of unpriced rC.
	sel := NewSelector(nil, nil, nil)
	snap := testSnapshot(domain.RoutingCostFirst, rA, rB, rC)
	chosen, err := sel.Select(snap, SelectInput{
		ModelName: "gpt-5",
		ReqCaps:   protocol.CapabilitySet(protocol.CapText),
		EstUsage:  domain.TokenUsage{InputTokens: 1000},
	})
	if err != nil || chosen.Route.RouteID != rB.RouteID {
		t.Fatalf("cost_first = (%v, %v), want rB", chosen, err)
	}

	// Hold rB's second slot too -> MaxConcurrency=2 stops rB and falls back to rA!
	chosen2, err := sel.Select(snap, SelectInput{ModelName: "gpt-5", EstUsage: domain.TokenUsage{InputTokens: 1000}})
	if err != nil || chosen2.Route.RouteID != rB.RouteID {
		t.Fatalf("expected second concurrent rB slot: %v %v", chosen2, err)
	}
	chosen3, err := sel.Select(snap, SelectInput{ModelName: "gpt-5", EstUsage: domain.TokenUsage{InputTokens: 1000}})
	if err != nil || chosen3.Route.RouteID != rA.RouteID {
		t.Fatalf("expected overflow to rA when rB full: %v %v", chosen3, err)
	}
	chosen.Release()
	chosen2.Release()
	chosen3.Release()

	// 2. Capability mismatch rejects File on chat-only subset.
	chatOnlySnap := testSnapshot(domain.RoutingPriorityWeighted, rA)
	if _, err := sel.Select(chatOnlySnap, SelectInput{
		ModelName: "gpt-5",
		ReqCaps:   protocol.CapabilitySet(protocol.CapFile),
	}); !errors.Is(err, protocol.ErrUnsupportedCapability) {
		t.Fatalf("expected ErrUnsupportedCapability, got %v", err)
	}

	// 3. sticky_cache consistently picks same route for identical seed.
	stickySnap := testSnapshot(domain.RoutingStickyCache, rA, rB, rC)
	seed := ComputeStickySeed(uuid.New(), "gpt-5", []byte("sys"), []byte("hello world"))
	var firstID uuid.UUID
	for i := 0; i < 10; i++ {
		picked, pickErr := sel.Select(stickySnap, SelectInput{ModelName: "gpt-5", StickySeed: seed})
		if pickErr != nil {
			t.Fatal(pickErr)
		}
		if i == 0 {
			firstID = picked.Route.RouteID
		} else if picked.Route.RouteID != firstID {
			t.Fatalf("sticky_cache drifted from %s to %s", firstID, picked.Route.RouteID)
		}
		picked.Release()
	}

	// 4. least_inflight picks lower inflight/weight ratio.
	infSel := NewSelector(nil, nil, nil)
	infSel.Concurrency.TryAcquire(rA.RouteID, 10)
	infSnap := testSnapshot(domain.RoutingLeastInflight, rA, rB)
	pickedInf, err := infSel.Select(infSnap, SelectInput{ModelName: "gpt-5"})
	if err != nil || pickedInf.Route.RouteID != rB.RouteID {
		t.Fatalf("least_inflight = (%v, %v), want rB", pickedInf, err)
	}
	pickedInf.Release()
	infSel.Concurrency.Release(rA.RouteID)

	// 5. least_latency updates EWMA and favors faster route.
	latSel := NewSelector(nil, nil, nil)
	latSel.Latency.ObserveTTFT(rA.RouteID, 500*time.Millisecond)
	latSel.Latency.ObserveTTFT(rB.RouteID, 20*time.Millisecond)
	latSnap := testSnapshot(domain.RoutingLeastLatency, rA, rB)
	pickedLat, err := latSel.Select(latSnap, SelectInput{ModelName: "gpt-5"})
	if err != nil || pickedLat.Route.RouteID != rB.RouteID {
		t.Fatalf("least_latency = (%v, %v), want rB", pickedLat, err)
	}
	pickedLat.Release()
}
