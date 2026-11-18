package billing

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/kafka"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/redis"
)

func TestBillingWALAppendPartialReplayAndBackpressure(t *testing.T) {
	dir := t.TempDir()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	wal, err := NewBillingWAL(dir, 3, logger)
	if err != nil {
		t.Fatalf("NewBillingWAL: %v", err)
	}
	t.Cleanup(func() {
		_ = wal.Close()
	})

	w1, w2, w3 := uuid.New(), uuid.New(), uuid.New()
	if err := wal.Append(w1, []byte(`{"id":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := wal.Append(w2, []byte(`{"id":2}`)); err != nil {
		t.Fatal(err)
	}
	if err := wal.Append(w3, []byte(`{"id":3}`)); err != nil {
		t.Fatal(err)
	}
	if !wal.IsBackpressured() || wal.PendingCount() != 3 {
		t.Fatalf("expected backpressure at 3 pending, got pending=%d", wal.PendingCount())
	}

	// Simulate restart recovery of pending count.
	_ = wal.Close()
	wal2, err := NewBillingWAL(dir, 3, logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = wal2.Close()
	})
	if wal2.PendingCount() != 3 {
		t.Fatalf("recovered pending = %d, want 3", wal2.PendingCount())
	}

	// Replay succeeds on entry 1, fails on entry 2 -> leaves 2 entries in .draining
	calls := 0
	err = wal2.ReplayOnce(context.Background(), func(_ context.Context, _ uuid.UUID, _ []byte) error {
		calls++
		if calls == 2 {
			return errors.New("broker down")
		}
		return nil
	})
	if err == nil {
		t.Fatal("expected partial replay error")
	}
	if wal2.PendingCount() != 2 || wal2.IsBackpressured() {
		t.Fatalf("expected pending=2 and not backpressured, got %d", wal2.PendingCount())
	}

	// Append new entry while .draining exists -> goes to billing.wal without blocking.
	if err := wal2.Append(uuid.New(), []byte(`{"id":4}`)); err != nil {
		t.Fatal(err)
	}

	// Replay succeeds on remaining 2 entries in .draining, then next ReplayOnce drains new billing.wal.
	var replayed []string
	sender := func(_ context.Context, _ uuid.UUID, payload []byte) error {
		replayed = append(replayed, string(payload))
		return nil
	}
	if err := wal2.ReplayOnce(context.Background(), sender); err != nil {
		t.Fatalf("ReplayOnce 2: %v", err)
	}
	if err := wal2.ReplayOnce(context.Background(), sender); err != nil {
		t.Fatalf("ReplayOnce 3: %v", err)
	}
	if len(replayed) != 3 || wal2.PendingCount() != 0 {
		t.Fatalf("replayed=%v pending=%d", replayed, wal2.PendingCount())
	}
	if _, statErr := os.Stat(filepath.Join(dir, walDrainingName)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("expected draining file removed, got %v", statErr)
	}
}

type fakeHoldStore struct {
	reserved bool
	settled  domain.Money
	released bool
}

func (f *fakeHoldStore) ReserveHold(_ context.Context, _, _ uuid.UUID, _, _ domain.Money, _ redis.WalletBalanceLoader) error {
	f.reserved = true
	return nil
}

func (f *fakeHoldStore) SettleHold(_ context.Context, _, _ uuid.UUID, actual domain.Money) error {
	f.settled = actual
	return nil
}

func (f *fakeHoldStore) ReleaseHold(_ context.Context, _, _ uuid.UUID) error {
	f.released = true
	return nil
}

type failingPublisher struct{}

func (f *failingPublisher) ProduceBillingAsync(_ context.Context, ev kafka.BillingSettlementEvent, onFailure func([]byte, error)) {
	raw, _ := json.Marshal(ev)
	onFailure(raw, errors.New("kafka offline"))
}

func (f *failingPublisher) ProduceBillingSync(_ context.Context, _ uuid.UUID, _ []byte) error {
	return nil
}

func TestGatewayBillingSpillsToWALOnKafkaFailure(t *testing.T) {
	dir := t.TempDir()
	wal, err := NewBillingWAL(dir, 10, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = wal.Close()
	})

	holds := &fakeHoldStore{}
	svc := NewGatewayService(holds, nil, &failingPublisher{}, wal, 0, slog.New(slog.NewTextHandler(io.Discard, nil)))

	wsID, reqID, walletID, priceID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	if err := svc.Reserve(context.Background(), wsID, reqID, 100_000_000); err != nil || !holds.reserved {
		t.Fatalf("Reserve failed: %v", err)
	}

	actual := svc.Settle(context.Background(), SettlementInput{
		RequestID:   reqID,
		WalletID:    walletID,
		WorkspaceID: wsID,
		Price: domain.PriceVersion{
			ID:               priceID,
			InputPerMillion:  100_000_000,
			OutputPerMillion: 200_000_000,
		},
		Usage: domain.TokenUsage{
			InputTokens:  500_000,
			OutputTokens: 250_000,
		},
		UsageSource: domain.UsageSourceUpstream,
		HeldAmount:  200_000_000,
	})
	if actual != 100_000_000 || holds.settled != 100_000_000 {
		t.Fatalf("settled = %d, holds.settled = %d", actual, holds.settled)
	}
	if wal.PendingCount() != 1 {
		t.Fatalf("expected 1 entry spilled to WAL, got %d", wal.PendingCount())
	}
}
