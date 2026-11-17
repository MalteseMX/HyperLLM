//go:build integration

package redis

import (
	"context"
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
)

func testRedisAddr() string {
	if addr := os.Getenv("HYPERLLM_REDIS_ADDR"); addr != "" {
		return addr
	}
	return "127.0.0.1:6379"
}

func TestRedisAuthCacheWalletScriptsAndPubSub(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := NewClient(ctx, testRedisAddr(), os.Getenv("HYPERLLM_REDIS_PASSWORD"), 0)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() {
		_ = client.Close()
	})

	kb, err := NewKeyBuilder("it-" + uuid.NewString())
	if err != nil {
		t.Fatalf("NewKeyBuilder: %v", err)
	}

	wsID := uuid.New()
	req1 := uuid.New()
	req2 := uuid.New()
	adjID := uuid.New()
	keyHash1 := "hash1-" + uuid.NewString()
	keyHash2 := "hash2-" + uuid.NewString()

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cleanCancel()
		_ = client.Del(cleanCtx,
			kb.AuthKey(keyHash1),
			kb.AuthKey(keyHash2),
			kb.WalletAvailable(wsID),
			kb.Hold(req1),
			kb.Hold(req2),
			kb.WalletAdjustment(adjID),
		).Err()
	})

	// 1. AuthCache Set/Get/Invalidate
	authCache := NewAuthCache(client, kb, time.Minute)
	cached := domain.CachedAPIKey{
		APIKeyID:        uuid.New(),
		WorkspaceID:     wsID,
		ProjectID:       uuid.New(),
		WalletID:        uuid.New(),
		Currency:        "USD",
		Status:          domain.APIKeyStatusActive,
		ProjectStatus:   domain.ProjectStatusActive,
		WorkspaceStatus: domain.WorkspaceStatusActive,
		WalletStatus:    domain.WalletStatusActive,
		ZDREnabled:      true,
	}
	if err := authCache.Set(ctx, keyHash1, cached); err != nil {
		t.Fatalf("AuthCache.Set: %v", err)
	}
	if err := authCache.Set(ctx, keyHash2, cached); err != nil {
		t.Fatalf("AuthCache.Set 2: %v", err)
	}
	gotAuth, hit, err := authCache.Get(ctx, keyHash1)
	if err != nil || !hit || gotAuth.WorkspaceID != wsID || !gotAuth.ZDREnabled {
		t.Fatalf("AuthCache.Get = (%+v, %v, %v)", gotAuth, hit, err)
	}
	if err := authCache.Invalidate(ctx, keyHash1, keyHash2); err != nil {
		t.Fatalf("AuthCache.Invalidate: %v", err)
	}
	if _, hit, err := authCache.Get(ctx, keyHash1); err != nil || hit {
		t.Fatalf("expected cache miss after Invalidate, got hit=%v err=%v", hit, err)
	}

	// 2. WalletStore singleflight cold-load + Lua reserve/settle/release/adjust
	store := NewWalletStore(client, kb)
	var loadCalls atomic.Int32
	loader := func(_ context.Context, _ uuid.UUID) (domain.Money, error) {
		loadCalls.Add(1)
		time.Sleep(20 * time.Millisecond)
		return 1_000_000_000, nil // 10.00000000
	}

	var g errgroup.Group
	for i := 0; i < 8; i++ {
		g.Go(func() error {
			_, e := store.EnsureAvailable(ctx, wsID, loader)
			return e
		})
	}
	if err := g.Wait(); err != nil {
		t.Fatalf("EnsureAvailable concurrent: %v", err)
	}
	if calls := loadCalls.Load(); calls != 1 {
		t.Fatalf("expected singleflight loader calls=1, got %d", calls)
	}

	// Reserve 4.00000000 -> avail 6.00000000
	if err := store.ReserveHold(ctx, wsID, req1, 400_000_000, 0, loader); err != nil {
		t.Fatalf("ReserveHold 1: %v", err)
	}
	// Reserve 7.00000000 (>6.00000000) -> ErrInsufficientBalance
	if err := store.ReserveHold(ctx, wsID, req2, 700_000_000, 0, loader); !errors.Is(err, domain.ErrInsufficientBalance) {
		t.Fatalf("expected ErrInsufficientBalance, got %v", err)
	}
	// Settle req1 with actual 2.50000000 -> refunds 1.50000000 -> avail 7.50000000
	if err := store.SettleHold(ctx, wsID, req1, 250_000_000); err != nil {
		t.Fatalf("SettleHold: %v", err)
	}
	avail, ok, err := store.GetAvailable(ctx, wsID)
	if err != nil || !ok || avail != 750_000_000 {
		t.Fatalf("available after settle = (%d, %v, %v), want 750000000", avail, ok, err)
	}

	// Reserve 2.00000000 on req2 then full ReleaseHold -> back to 7.50000000
	if err := store.ReserveHold(ctx, wsID, req2, 200_000_000, 0, loader); err != nil {
		t.Fatalf("ReserveHold 2: %v", err)
	}
	if err := store.ReleaseHold(ctx, wsID, req2); err != nil {
		t.Fatalf("ReleaseHold: %v", err)
	}
	avail, _, err = store.GetAvailable(ctx, wsID)
	if err != nil || avail != 750_000_000 {
		t.Fatalf("available after release = (%d, %v), want 750000000", avail, err)
	}

	// Idempotent wallet adjustment (+5.00000000 applied once, duplicate ignored)
	applied, err := store.AdjustAvailable(ctx, wsID, adjID, 500_000_000)
	if err != nil || !applied {
		t.Fatalf("AdjustAvailable 1 = (%v, %v)", applied, err)
	}
	appliedDup, err := store.AdjustAvailable(ctx, wsID, adjID, 500_000_000)
	if err != nil || appliedDup {
		t.Fatalf("AdjustAvailable dup = (%v, %v)", appliedDup, err)
	}
	avail, _, err = store.GetAvailable(ctx, wsID)
	if err != nil || avail != 1_250_000_000 {
		t.Fatalf("available after adjust = (%d, %v), want 1250000000", avail, err)
	}

	// 3. ConfigPubSub
	pubsub := NewConfigPubSub(client, kb)
	signals, closeSub, err := pubsub.SubscribeReload(ctx)
	if err != nil {
		t.Fatalf("SubscribeReload: %v", err)
	}
	t.Cleanup(func() {
		_ = closeSub()
	})

	if err := pubsub.PublishReload(ctx); err != nil {
		t.Fatalf("PublishReload: %v", err)
	}
	select {
	case <-signals:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for PubSub reload signal")
	}
}
