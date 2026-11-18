//go:build integration

package tenant

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/crypto"
	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/audit"
)

type spyInvalidator struct {
	hashes []string
}

func (s *spyInvalidator) Invalidate(_ context.Context, hashes ...string) error {
	s.hashes = append(s.hashes, hashes...)
	return nil
}

func TestTenantLastOwnerSuperAdminAndCacheInvalidation(t *testing.T) {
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

	txMgr := postgres.NewTxManager(pool)
	accounts := postgres.NewAccountRepo(txMgr)
	tenants := postgres.NewTenantRepo(txMgr)
	auditRec := audit.NewRecorder(postgres.NewAuditRepo(txMgr))
	invalidator := &spyInvalidator{}
	svc := NewService(txMgr, accounts, tenants, auditRec, crypto.NewPasswordHasher(), invalidator, slog.New(slog.NewTextHandler(io.Discard, nil)))

	suffix := uuid.NewString()
	var adminID, user1ID, user2ID, wsID uuid.UUID
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		if wsID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, "DELETE FROM audit_log WHERE workspace_id = $1", wsID)
			_, _ = pool.Exec(cleanCtx, "DELETE FROM api_key WHERE workspace_id = $1", wsID)
			_, _ = pool.Exec(cleanCtx, "DELETE FROM project WHERE workspace_id = $1", wsID)
			_, _ = pool.Exec(cleanCtx, "DELETE FROM workspace_member WHERE workspace_id = $1", wsID)
			_, _ = pool.Exec(cleanCtx, "DELETE FROM workspace WHERE id = $1", wsID)
		}
		if adminID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, "DELETE FROM audit_log WHERE actor_admin_id = $1", adminID)
			_, _ = pool.Exec(cleanCtx, "DELETE FROM admin_account WHERE id = $1", adminID)
		}
		if user1ID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, "DELETE FROM user_account WHERE id = $1", user1ID)
		}
		if user2ID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, "DELETE FROM user_account WHERE id = $1", user2ID)
		}
	})

	adm, err := svc.CreateAdmin(ctx, Actor{}, "super-"+suffix+"@example.com", nil, domain.AdminRoleSuperAdmin, "password123")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	adminID = adm.ID
	actor := Actor{AdminID: &adminID}

	// Only 1 active super_admin in clean DB -> demote/suspend must fail with 422.
	demote := domain.AdminRoleAdmin
	if _, err := svc.UpdateAdmin(ctx, actor, adminID, AdminUpdateInput{Role: &demote}); !errors.Is(err, domain.ErrUnprocessable) {
		t.Fatalf("expected ErrUnprocessable demoting last super_admin, got %v", err)
	}

	u1, err := svc.CreateUser(ctx, actor, "u1-"+suffix+"@example.com", nil, "password123")
	if err != nil {
		t.Fatal(err)
	}
	user1ID = u1.ID
	u2, err := svc.CreateUser(ctx, actor, "u2-"+suffix+"@example.com", nil, "password123")
	if err != nil {
		t.Fatal(err)
	}
	user2ID = u2.ID

	ws, err := svc.CreateWorkspace(ctx, actor, "Tenant WS", "ws-"+suffix, &u1.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	wsID = ws.ID

	// Last owner invariant (422)
	if _, err := svc.UpdateMemberRole(ctx, actor, ws.ID, u1.ID, domain.MemberRoleAdmin); !errors.Is(err, domain.ErrUnprocessable) {
		t.Fatalf("expected ErrUnprocessable demoting last owner, got %v", err)
	}
	if err := svc.RemoveMember(ctx, actor, ws.ID, u1.ID); !errors.Is(err, domain.ErrUnprocessable) {
		t.Fatalf("expected ErrUnprocessable removing last owner, got %v", err)
	}

	// Invite by email works
	emailU2 := u2.Email
	if _, err := svc.AddMember(ctx, actor, ws.ID, nil, &emailU2, domain.MemberRoleMember); err != nil {
		t.Fatalf("AddMember by email: %v", err)
	}

	proj, err := svc.CreateProject(ctx, actor, ws.ID, "Proj", "proj")
	if err != nil {
		t.Fatal(err)
	}
	key, plaintext, err := svc.CreateAPIKey(ctx, actor, proj.ID, "key-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if plaintext == "" || key.KeyHash == "" {
		t.Fatal("expected generated API key plaintext and hash")
	}

	// Toggling zdr_enabled invalidates active API keys in workspace.
	zdr := true
	if _, err := svc.UpdateWorkspaceAdmin(ctx, actor, ws.ID, WorkspaceUpdateInput{ZDREnabled: &zdr}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(invalidator.hashes, key.KeyHash) {
		t.Fatalf("expected workspace zdr toggle to invalidate key hash %q", key.KeyHash)
	}

	invalidator.hashes = nil
	if _, err := svc.RevokeAPIKey(ctx, actor, key.ID); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(invalidator.hashes, key.KeyHash) {
		t.Fatalf("expected RevokeAPIKey to invalidate key hash %q", key.KeyHash)
	}
}
