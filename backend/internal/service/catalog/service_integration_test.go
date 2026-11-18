//go:build integration

package catalog

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/crypto"
	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/audit"
)

type spyReloader struct {
	count int
}

func (s *spyReloader) PublishReload(_ context.Context) error {
	s.count++
	return nil
}

func TestCatalogLifecycleEncryptionAndReloadSignals(t *testing.T) {
	dsn := os.Getenv("HYPERLLM_POSTGRES_DSN")
	if dsn == "" {
		t.Fatal("HYPERLLM_POSTGRES_DSN must be set for integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	cipher, err := crypto.NewCredentialCipher("v1", base64.StdEncoding.EncodeToString(key), "")
	if err != nil {
		t.Fatal(err)
	}

	txMgr := postgres.NewTxManager(pool)
	reloader := &spyReloader{}
	svc := NewService(
		txMgr,
		postgres.NewCatalogRepo(txMgr),
		audit.NewRecorder(postgres.NewAuditRepo(txMgr)),
		cipher,
		reloader,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	suffix := uuid.NewString()
	var provID, pmID, grpID, dsID, rtID uuid.UUID
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		if rtID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, "DELETE FROM route WHERE id = $1", rtID)
		}
		if dsID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, "DELETE FROM price_version WHERE downstream_model_id = $1", dsID)
			_, _ = pool.Exec(cleanCtx, "DELETE FROM downstream_model WHERE id = $1", dsID)
		}
		if grpID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, "DELETE FROM model_group WHERE id = $1", grpID)
		}
		if pmID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, "DELETE FROM provider_model WHERE id = $1", pmID)
		}
		if provID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, "DELETE FROM provider WHERE id = $1", provID)
		}
		_, _ = pool.Exec(cleanCtx, "DELETE FROM audit_log WHERE object_id IN ($1, $2, $3, $4, $5)",
			provID.String(), pmID.String(), grpID.String(), dsID.String(), rtID.String())
	})

	secret := "sk-upstream-initial"
	prov, err := svc.CreateProvider(ctx, Actor{}, "openai-"+suffix, "https://api.openai.com/", &secret)
	if err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}
	provID = prov.ID
	if prov.BaseURL != "https://api.openai.com/v1" || !prov.HasCredential || prov.CredentialCiphertext == nil {
		t.Fatalf("unexpected provider: %+v", prov)
	}
	dec, err := cipher.Decrypt(*prov.CredentialCiphertext, *prov.CredentialKeyVersion)
	if err != nil || dec != secret {
		t.Fatalf("Decrypt provider credential = (%q, %v)", dec, err)
	}

	provCleared, err := svc.DeleteProviderCredential(ctx, Actor{}, provID)
	if err != nil || provCleared.HasCredential {
		t.Fatalf("DeleteProviderCredential = (%+v, %v)", provCleared, err)
	}

	pm, err := svc.CreateProviderModel(ctx, Actor{}, provID, "gpt-5", "openai_chat", nil)
	if err != nil {
		t.Fatal(err)
	}
	pmID = pm.ID

	grp, err := svc.CreateModelGroup(ctx, Actor{}, "grp-"+suffix, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	grpID = grp.ID

	dm, err := svc.CreateDownstreamModel(ctx, Actor{}, grpID, "ds-"+suffix, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dsID = dm.ID

	limit := 10
	rt, err := svc.CreateRoute(ctx, Actor{}, dsID, pmID, 1, 5, &limit)
	if err != nil {
		t.Fatal(err)
	}
	rtID = rt.ID

	// Clear max_concurrency with MaxConcurrencySet=true & nil
	rtCleared, err := svc.UpdateRoute(ctx, Actor{}, rtID, RouteUpdateInput{MaxConcurrencySet: true, MaxConcurrency: nil})
	if err != nil || rtCleared.MaxConcurrency != nil {
		t.Fatalf("UpdateRoute clear concurrency = (%+v, %v)", rtCleared, err)
	}

	if _, err := svc.CreatePriceVersion(ctx, Actor{}, CreatePriceInput{
		Scope:             domain.PriceScopeDownstream,
		DownstreamModelID: &dsID,
		Currency:          "USD",
		InputPerMillion:   "1.50000000",
		OutputPerMillion:  "6.00000000",
		EffectiveAt:       time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	if reloader.count != 8 {
		t.Fatalf("expected 8 config reload signals across catalog mutations, got %d", reloader.count)
	}
}
