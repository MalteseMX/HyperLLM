//go:build integration

package postgres

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
)

func TestRepositoriesEndToEnd(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := NewPool(ctx, testPostgresDSN(t))
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	t.Cleanup(pool.Close)

	txMgr := NewTxManager(pool)
	accounts := NewAccountRepo(txMgr)
	tenants := NewTenantRepo(txMgr)
	catalog := NewCatalogRepo(txMgr)
	wallets := NewWalletRepo(txMgr)
	gateway := NewGatewayRepo(txMgr)

	suffix := uuid.NewString()
	var userID, workspaceID, providerID, groupID, dsModelID, routeID uuid.UUID

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		if routeID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, "DELETE FROM route WHERE id = $1", routeID)
		}
		if dsModelID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, "DELETE FROM price_version WHERE downstream_model_id = $1", dsModelID)
			_, _ = pool.Exec(cleanCtx, "DELETE FROM downstream_model WHERE id = $1", dsModelID)
		}
		if groupID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, "DELETE FROM model_group WHERE id = $1", groupID)
		}
		if providerID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, "DELETE FROM provider_model WHERE provider_id = $1", providerID)
			_, _ = pool.Exec(cleanCtx, "DELETE FROM provider WHERE id = $1", providerID)
		}
		if workspaceID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, "DELETE FROM api_key WHERE workspace_id = $1", workspaceID)
			_, _ = pool.Exec(cleanCtx, "DELETE FROM project WHERE workspace_id = $1", workspaceID)
			_, _ = pool.Exec(cleanCtx, "DELETE FROM wallet WHERE workspace_id = $1", workspaceID)
			_, _ = pool.Exec(cleanCtx, "DELETE FROM workspace_member WHERE workspace_id = $1", workspaceID)
			_, _ = pool.Exec(cleanCtx, "DELETE FROM workspace WHERE id = $1", workspaceID)
		}
		if userID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, "DELETE FROM user_account WHERE id = $1", userID)
		}
	})

	err = txMgr.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		user, uErr := accounts.CreateUser(ctx, qtx, "repo-"+suffix+"@example.com", nil, "hash")
		if uErr != nil {
			return uErr
		}
		userID = user.ID

		ws, wsErr := tenants.CreateWorkspace(ctx, qtx, "Repo WS", "repo-"+suffix, true)
		if wsErr != nil {
			return wsErr
		}
		workspaceID = ws.ID

		if _, mErr := tenants.AddMember(ctx, qtx, ws.ID, user.ID, domain.MemberRoleOwner); mErr != nil {
			return mErr
		}
		proj, pErr := tenants.CreateProject(ctx, qtx, ws.ID, "Default", "default")
		if pErr != nil {
			return pErr
		}
		if _, wErr := wallets.Create(ctx, qtx, ws.ID, "USD"); wErr != nil {
			return wErr
		}
		if _, kErr := tenants.CreateAPIKey(ctx, qtx, ws.ID, proj.ID, "key-1", "sk-123456789", "hash-"+suffix, nil); kErr != nil {
			return kErr
		}

		prov, prErr := catalog.CreateProvider(ctx, qtx, "prov-"+suffix, "https://api.openai.com/v1", nil, nil)
		if prErr != nil {
			return prErr
		}
		providerID = prov.ID

		pm, pmErr := catalog.CreateProviderModel(ctx, qtx, domain.ProviderModel{
			ProviderID:    prov.ID,
			UpstreamModel: "gpt-5",
			Protocol:      "openai_chat",
		})
		if pmErr != nil {
			return pmErr
		}

		mg, mgErr := catalog.CreateModelGroup(ctx, qtx, "grp-"+suffix, nil, domain.RoutingPriorityWeighted)
		if mgErr != nil {
			return mgErr
		}
		groupID = mg.ID

		dm, dmErr := catalog.CreateDownstreamModel(ctx, qtx, domain.DownstreamModel{
			ModelGroupID: mg.ID,
			Name:         "model-" + suffix,
		})
		if dmErr != nil {
			return dmErr
		}
		dsModelID = dm.ID

		rt, rtErr := catalog.CreateRoute(ctx, qtx, domain.Route{
			DownstreamModelID: dm.ID,
			ProviderModelID:   pm.ID,
			Priority:          1,
			Weight:            10,
		})
		if rtErr != nil {
			return rtErr
		}
		routeID = rt.ID

		if _, pvErr := catalog.CreatePriceVersion(ctx, qtx, domain.PriceVersion{
			Scope:             domain.PriceScopeDownstream,
			DownstreamModelID: &dm.ID,
			Currency:          "USD",
			InputPerMillion:   100_000_000,
			OutputPerMillion:  200_000_000,
			EffectiveAt:       time.Now().UTC().Add(-time.Minute),
		}); pvErr != nil {
			return pvErr
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WithinTx setup: %v", err)
	}

	// Verify unique violation maps to domain.ErrConflict.
	err = txMgr.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		_, cErr := tenants.CreateWorkspace(ctx, qtx, "Dup WS", "repo-"+suffix, false)
		return cErr
	})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate slug err = %v, want domain.ErrConflict", err)
	}

	// Verify GatewayRepo auth lookup and snapshot dataset loading.
	authRow, err := gateway.LookupAuthByKeyHash(ctx, "hash-"+suffix)
	if err != nil {
		t.Fatalf("LookupAuthByKeyHash: %v", err)
	}
	if authRow.WorkspaceID != workspaceID || !authRow.ZDREnabled || authRow.Currency != "USD" {
		t.Fatalf("unexpected auth row: %+v", authRow)
	}

	ds, err := gateway.LoadSnapshotDataset(ctx)
	if err != nil {
		t.Fatalf("LoadSnapshotDataset: %v", err)
	}
	if len(ds.Models) == 0 || len(ds.Routes) == 0 {
		t.Fatalf("expected non-empty snapshot dataset: %+v", ds)
	}
	if _, ok := ds.DownstreamPrices[dsModelID]; !ok {
		t.Fatal("missing effective downstream price in snapshot dataset")
	}
}

func testPostgresDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("HYPERLLM_POSTGRES_DSN")
	if dsn == "" {
		t.Fatal("HYPERLLM_POSTGRES_DSN must be set for integration tests")
	}
	return dsn
}

func TestMigrationsAndSQLCRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	dsn := testPostgresDSN(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	pool, err := NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := MigratePool(ctx, pool, MigrationUp, logger); err != nil {
		t.Fatalf("MigratePool up: %v", err)
	}
	if err := MigratePool(ctx, pool, MigrationStatus, logger); err != nil {
		t.Fatalf("MigratePool status: %v", err)
	}

	txMgr := NewTxManager(pool)
	sentinelErr := errors.New("rollback sentinel")
	err = txMgr.WithinTx(ctx, func(_ *sqlcdb.Queries) error {
		return sentinelErr
	})
	if !errors.Is(err, sentinelErr) {
		t.Fatalf("WithinTx error = %v, want %v", err, sentinelErr)
	}

	slug := "it-" + uuid.NewString()
	var workspaceID uuid.UUID
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if workspaceID != uuid.Nil {
			if _, execErr := pool.Exec(cleanupCtx, "DELETE FROM audit_log WHERE workspace_id = $1", workspaceID); execErr != nil {
				t.Errorf("cleanup audit_log: %v", execErr)
			}
			if _, execErr := pool.Exec(cleanupCtx, "DELETE FROM wallet_adjustment WHERE workspace_id = $1", workspaceID); execErr != nil {
				t.Errorf("cleanup wallet_adjustment: %v", execErr)
			}
			if _, execErr := pool.Exec(cleanupCtx, "DELETE FROM wallet WHERE workspace_id = $1", workspaceID); execErr != nil {
				t.Errorf("cleanup wallet: %v", execErr)
			}
			if _, execErr := pool.Exec(cleanupCtx, "DELETE FROM workspace WHERE id = $1", workspaceID); execErr != nil {
				t.Errorf("cleanup workspace: %v", execErr)
			}
		}
		if _, execErr := pool.Exec(cleanupCtx, "DELETE FROM billing_offset_checkpoint WHERE topic = $1", "it."+slug); execErr != nil {
			t.Errorf("cleanup billing_offset_checkpoint: %v", execErr)
		}
	})

	if scanErr := pool.QueryRow(ctx,
		"INSERT INTO workspace (name, slug) VALUES ($1, $2) RETURNING id",
		"Integration Workspace", slug,
	).Scan(&workspaceID); scanErr != nil {
		t.Fatalf("insert workspace: %v", scanErr)
	}

	var walletID uuid.UUID
	err = txMgr.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		created, createErr := qtx.CreateWallet(ctx, sqlcdb.CreateWalletParams{
			WorkspaceID: workspaceID,
			Currency:    "USD",
		})
		if createErr != nil {
			return createErr
		}
		walletID = created.ID

		updated, deltaErr := qtx.ApplyWalletBalanceDelta(ctx, sqlcdb.ApplyWalletBalanceDeltaParams{
			DeltaUnits: 1234567891, // 12.34567891
			WalletID:   walletID,
		})
		if deltaErr != nil {
			return deltaErr
		}
		if updated.BalanceUnits != 1234567891 || updated.Version != 1 {
			t.Fatalf("unexpected wallet after delta: %+v", updated)
		}

		var batchErr error
		qtx.ApplyWalletBalanceDeltas(ctx, []sqlcdb.ApplyWalletBalanceDeltasParams{
			{DeltaUnits: -234567891, WalletID: walletID},
		}).Exec(func(_ int, execErr error) {
			if execErr != nil && batchErr == nil {
				batchErr = execErr
			}
		})
		if batchErr != nil {
			return batchErr
		}

		idemKey := "adj-" + uuid.NewString()
		reason := "integration credit"
		adj, adjErr := qtx.InsertWalletAdjustment(ctx, sqlcdb.InsertWalletAdjustmentParams{
			WalletID:          walletID,
			WorkspaceID:       workspaceID,
			IdempotencyKey:    &idemKey,
			Direction:         "credit",
			AmountUnits:       1000000000,
			BalanceAfterUnits: 1000000000,
			Reason:            &reason,
		})
		if adjErr != nil {
			return adjErr
		}
		if adj.AmountUnits != 1000000000 || adj.BalanceAfterUnits != 1000000000 {
			t.Fatalf("unexpected adjustment units: %+v", adj)
		}

		qtx.UpsertBillingOffsetCheckpoints(ctx, []sqlcdb.UpsertBillingOffsetCheckpointsParams{
			{Topic: "it." + slug, Partition: 0, LastOffset: 42},
		}).Exec(func(_ int, execErr error) {
			if execErr != nil && batchErr == nil {
				batchErr = execErr
			}
		})
		if batchErr != nil {
			return batchErr
		}

		checkpoints, lockErr := qtx.LockBillingOffsetCheckpoints(ctx, sqlcdb.LockBillingOffsetCheckpointsParams{
			Topic:      "it." + slug,
			Partitions: []int32{0},
		})
		if lockErr != nil {
			return lockErr
		}
		if len(checkpoints) != 1 || checkpoints[0].LastOffset != 42 {
			t.Fatalf("unexpected checkpoints: %+v", checkpoints)
		}

		addr := netip.MustParseAddr("192.0.2.10")
		auditRow, auditErr := qtx.InsertAuditLog(ctx, sqlcdb.InsertAuditLogParams{
			WorkspaceID: &workspaceID,
			Action:      "adjust",
			ObjectType:  "wallet",
			ObjectID:    walletID.String(),
			BeforeJson:  []byte(`{"balance":"0.00000000"}`),
			AfterJson:   []byte(`{"balance":"10.00000000"}`),
			Ip:          &addr,
		})
		if auditErr != nil {
			return auditErr
		}
		if auditRow.Ip == nil || *auditRow.Ip != addr {
			t.Fatalf("unexpected audit ip: %v", auditRow.Ip)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WithinTx round-trip: %v", err)
	}

	gotWallet, err := txMgr.Queries().GetWalletByWorkspaceID(ctx, workspaceID)
	if err != nil {
		t.Fatalf("GetWalletByWorkspaceID: %v", err)
	}
	if gotWallet.BalanceUnits != 1000000000 || gotWallet.Version != 2 {
		t.Fatalf("final wallet = %+v, want balance_units=1000000000 version=2", gotWallet)
	}

	audits, err := txMgr.Queries().ListAuditLogsByWorkspace(ctx, sqlcdb.ListAuditLogsByWorkspaceParams{
		WorkspaceID:  workspaceID,
		LimitPlusOne: 10,
		RowOffset:    0,
	})
	if err != nil {
		t.Fatalf("ListAuditLogsByWorkspace: %v", err)
	}
	if len(audits) != 1 || audits[0].Action != "adjust" {
		t.Fatalf("unexpected audits: %+v", audits)
	}

	err = txMgr.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		if _, updateErr := qtx.UpdateWalletStatus(ctx, sqlcdb.UpdateWalletStatusParams{
			Status:      "suspended",
			WorkspaceID: workspaceID,
		}); updateErr != nil {
			return updateErr
		}
		return pgx.ErrTxClosed
	})
	if !errors.Is(err, pgx.ErrTxClosed) {
		t.Fatalf("expected rollback error, got %v", err)
	}
	gotAfterRollback, err := txMgr.Queries().GetWalletByWorkspaceID(ctx, workspaceID)
	if err != nil || gotAfterRollback.Status != "active" {
		t.Fatalf("wallet status after rollback = %q (err=%v), want active", gotAfterRollback.Status, err)
	}
}
