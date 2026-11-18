//go:build integration

package billing

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/kafka"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/redis"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/audit"
)

func TestWalletAdjustSyncAndWorkerExactlyOnce(t *testing.T) {
	dsn := os.Getenv("HYPERLLM_POSTGRES_DSN")
	if dsn == "" {
		t.Fatal("HYPERLLM_POSTGRES_DSN must be set")
	}
	redisAddr := os.Getenv("HYPERLLM_REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6379"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	rc, err := redis.NewClient(ctx, redisAddr, os.Getenv("HYPERLLM_REDIS_PASSWORD"), 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rc.Close()
	})

	kb, err := redis.NewKeyBuilder("it-" + uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	walletStore := redis.NewWalletStore(rc, kb)
	txMgr := postgres.NewTxManager(pool)
	walletRepo := postgres.NewWalletRepo(txMgr)
	tenantRepo := postgres.NewTenantRepo(txMgr)
	auditRec := audit.NewRecorder(postgres.NewAuditRepo(txMgr))

	wsID := uuid.New()
	slug := "bill-it-" + uuid.NewString()
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_ = rc.Del(cleanCtx, kb.WalletAvailable(wsID)).Err()
		_, _ = pool.Exec(cleanCtx, "DELETE FROM audit_log WHERE workspace_id = $1", wsID)
		_, _ = pool.Exec(cleanCtx, "DELETE FROM wallet_adjustment WHERE workspace_id = $1", wsID)
		_, _ = pool.Exec(cleanCtx, "DELETE FROM wallet WHERE workspace_id = $1", wsID)
		_, _ = pool.Exec(cleanCtx, "DELETE FROM workspace WHERE id = $1", wsID)
		_, _ = pool.Exec(cleanCtx, "DELETE FROM billing_offset_checkpoint WHERE topic = $1 AND partition = 99", kafka.TopicBillingV1)
	})

	if _, err := pool.Exec(ctx, "INSERT INTO workspace (id, name, slug) VALUES ($1, $2, $3)", wsID, "Bill WS", slug); err != nil {
		t.Fatal(err)
	}

	svc := NewWalletService(txMgr, walletRepo, tenantRepo, auditRec, walletStore, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	wallet, err := svc.CreateWallet(ctx, Actor{}, wsID, "USD")
	if err != nil {
		t.Fatalf("CreateWallet: %v", err)
	}

	// Warm Redis cache first via EnsureAvailable (0)
	if _, err := walletStore.EnsureAvailable(ctx, wsID, func(context.Context, uuid.UUID) (domain.Money, error) {
		return 0, nil
	}); err != nil {
		t.Fatal(err)
	}

	idem := "idem-" + uuid.NewString()
	adj, err := svc.AdjustWallet(ctx, Actor{}, wsID, AdjustWalletInput{
		Direction:      domain.AdjustmentCredit,
		Amount:         "25.50000000",
		IdempotencyKey: &idem,
	})
	if err != nil {
		t.Fatalf("AdjustWallet: %v", err)
	}
	// Duplicate idempotency_key returns same record without double crediting.
	adjDup, err := svc.AdjustWallet(ctx, Actor{}, wsID, AdjustWalletInput{
		Direction:      domain.AdjustmentCredit,
		Amount:         "25.50000000",
		IdempotencyKey: &idem,
	})
	if err != nil || adjDup.ID != adj.ID {
		t.Fatalf("duplicate AdjustWallet = (%+v, %v)", adjDup, err)
	}

	gotWallet, err := svc.GetWallet(ctx, wsID)
	if err != nil || gotWallet.Balance != 2_550_000_000 {
		t.Fatalf("GetWallet = (%+v, %v), want 2550000000", gotWallet, err)
	}

	// Test WorkerProcessor Exactly-Once checkpointing on synthetic partition 99.
	wp := NewWorkerProcessor(txMgr)
	ev1, _ := json.Marshal(kafka.BillingSettlementEvent{
		RequestID:      uuid.New(),
		WalletID:       wallet.ID,
		WorkspaceID:    wsID,
		PriceVersionID: uuid.New(),
		Amount:         "5.50000000",
	})
	ev2, _ := json.Marshal(kafka.BillingSettlementEvent{
		RequestID:      uuid.New(),
		WalletID:       wallet.ID,
		WorkspaceID:    wsID,
		PriceVersionID: uuid.New(),
		Amount:         "2.00000000",
	})
	recs := []*kgo.Record{
		{Topic: kafka.TopicBillingV1, Partition: 99, Offset: 10, Value: ev1},
		{Topic: kafka.TopicBillingV1, Partition: 99, Offset: 11, Value: ev2},
	}
	if err := wp.ProcessBatch(ctx, recs); err != nil {
		t.Fatalf("ProcessBatch 1: %v", err)
	}
	// Re-process exact same offsets -> idempotently skipped!
	if err := wp.ProcessBatch(ctx, recs); err != nil {
		t.Fatalf("ProcessBatch replay: %v", err)
	}

	pgWallet, err := walletRepo.GetByWorkspaceID(ctx, nil, wsID)
	if err != nil {
		t.Fatal(err)
	}
	// 25.50 - 5.50 - 2.00 = 18.00
	if pgWallet.Balance != 1_800_000_000 {
		t.Fatalf("PG wallet balance after worker batch = %s, want 18.00000000", pgWallet.Balance)
	}
}
