package snapshot

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/crypto"
	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/protocol"
)

type fakeLoader struct {
	mu      sync.Mutex
	dataset postgres.SnapshotDataset
	err     error
	calls   atomic.Int32
}

func (f *fakeLoader) LoadSnapshotDataset(_ context.Context) (postgres.SnapshotDataset, error) {
	f.calls.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return postgres.SnapshotDataset{}, f.err
	}
	return f.dataset, nil
}

type fakeSub struct {
	ch chan struct{}
}

func (s *fakeSub) SubscribeReload(_ context.Context) (<-chan struct{}, func() error, error) {
	return s.ch, func() error { return nil }, nil
}

func TestBuildSnapshotEmptyAndDecryptionAndPriorityOrder(t *testing.T) {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	cipher, err := crypto.NewCredentialCipher("v1", base64.StdEncoding.EncodeToString(key), "")
	if err != nil {
		t.Fatal(err)
	}

	// Empty dataset boots safely.
	emptySnap := BuildSnapshot(postgres.SnapshotDataset{LoadedAt: time.Now().UTC()}, cipher, nil)
	if emptySnap == nil || len(emptySnap.ModelsByName) != 0 {
		t.Fatalf("expected non-nil empty snapshot, got %+v", emptySnap)
	}

	encKey, ver, err := cipher.Encrypt("sk-provider-secret")
	if err != nil {
		t.Fatal(err)
	}
	dmID := uuid.New()
	pm1 := uuid.New()
	pm2 := uuid.New()
	rLow := uuid.New()
	rHigh := uuid.New()

	snap := BuildSnapshot(postgres.SnapshotDataset{
		LoadedAt: time.Now().UTC(),
		Models: []postgres.SnapshotModelRecord{{
			ID:               dmID,
			Name:             "gpt-5",
			RoutingStrategy:  domain.RoutingLeastLatency,
			CapabilitiesJSON: []byte(`{"file":false}`),
		}},
		Routes: []postgres.SnapshotRouteRecord{
			{
				RouteID:              rLow,
				DownstreamModelID:    dmID,
				ProviderModelID:      pm1,
				Priority:             2,
				Weight:               10,
				UpstreamModel:        "claude-sonnet-4-5",
				Protocol:             string(protocol.ProtocolAnthropicMessages),
				ProviderID:           uuid.New(),
				BaseURL:              "https://api.anthropic.com/v1",
				CredentialCiphertext: &encKey,
				CredentialKeyVersion: &ver,
			},
			{
				RouteID:              rHigh,
				DownstreamModelID:    dmID,
				ProviderModelID:      pm2,
				Priority:             1,
				Weight:               10,
				UpstreamModel:        "gpt-5",
				Protocol:             string(protocol.ProtocolOpenAIResponses),
				ProviderModelCaps:    []byte(`{"web_search":true}`),
				ProviderID:           uuid.New(),
				BaseURL:              "https://api.openai.com/v1",
				CredentialCiphertext: &encKey,
				CredentialKeyVersion: &ver,
			},
		},
		DownstreamPrices: map[uuid.UUID]domain.PriceVersion{
			dmID: {ID: uuid.New(), Currency: "USD", InputPerMillion: 100_000_000},
		},
	}, cipher, nil)

	mv := snap.ModelsByName["gpt-5"]
	if mv == nil || !mv.HasPrice || len(mv.PriorityBuckets) != 2 {
		t.Fatalf("unexpected model view: %+v", mv)
	}
	if mv.PriorityBuckets[0].Priority != 1 || mv.PriorityBuckets[0].Routes[0].AuthHeaderName != "Authorization" {
		t.Fatalf("unexpected primary bucket: %+v", mv.PriorityBuckets[0].Routes[0])
	}
	if mv.PriorityBuckets[0].Routes[0].AuthHeaderValue != "Bearer sk-provider-secret" ||
		!mv.PriorityBuckets[0].Routes[0].EffectiveCaps.Has(protocol.CapHostedWebSearch) ||
		mv.PriorityBuckets[0].Routes[0].EffectiveCaps.Has(protocol.CapFile) {
		t.Fatalf("capabilities/auth resolution failed: %+v", mv.PriorityBuckets[0].Routes[0])
	}
	if mv.PriorityBuckets[1].Routes[0].AuthHeaderName != "x-api-key" ||
		mv.PriorityBuckets[1].Routes[0].AuthHeaderValue != "sk-provider-secret" {
		t.Fatalf("anthropic auth header resolution failed: %+v", mv.PriorityBuckets[1].Routes[0])
	}
}

func TestStoreDebounceAndRetainsOldSnapshotOnError(t *testing.T) {
	loader := &fakeLoader{
		dataset: postgres.SnapshotDataset{
			LoadedAt: time.Now().UTC(),
			Models:   []postgres.SnapshotModelRecord{{ID: uuid.New(), Name: "m1"}},
		},
	}
	var failCount atomic.Int32
	store := NewStore(loader, nil, nil,
		WithDebounceDelay(30*time.Millisecond),
		WithPeriodicInterval(80*time.Millisecond),
		WithOnReloadFailure(func(error) { failCount.Add(1) }),
	)
	if err := store.LoadOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	initial := store.Current()
	if initial == nil || initial.ModelsByName["m1"] == nil {
		t.Fatal("expected initial snapshot m1")
	}

	sub := &fakeSub{ch: make(chan struct{}, 8)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go store.Start(ctx, sub)

	// Update dataset to m2 and burst 5 Pub/Sub notifications -> should coalesce into 1 debounced reload.
	loader.mu.Lock()
	loader.dataset = postgres.SnapshotDataset{
		LoadedAt: time.Now().UTC(),
		Models:   []postgres.SnapshotModelRecord{{ID: uuid.New(), Name: "m2"}},
	}
	loader.mu.Unlock()

	for i := 0; i < 5; i++ {
		sub.ch <- struct{}{}
	}
	time.Sleep(55 * time.Millisecond)
	if cur := store.Current(); cur == nil || cur.ModelsByName["m2"] == nil {
		t.Fatalf("expected debounced snapshot m2, got %+v", cur)
	}
	callsAfterDebounce := loader.calls.Load()
	if callsAfterDebounce > 3 {
		t.Fatalf("debounce did not coalesce bursts: loader calls=%d", callsAfterDebounce)
	}

	// Inject error -> must retain m2 snapshot.
	loader.mu.Lock()
	loader.err = errors.New("pg down")
	loader.mu.Unlock()

	sub.ch <- struct{}{}
	time.Sleep(110 * time.Millisecond)
	if cur := store.Current(); cur == nil || cur.ModelsByName["m2"] == nil || failCount.Load() == 0 {
		t.Fatalf("expected retained m2 snapshot on error and recorded failure, got cur=%+v fails=%d", cur, failCount.Load())
	}
}
