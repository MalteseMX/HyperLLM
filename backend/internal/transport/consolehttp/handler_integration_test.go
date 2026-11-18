//go:build integration

package consolehttp

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/crypto"
	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/clickhouse"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/kafka"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/redis"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/audit"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/auth"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/billing"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/catalog"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/requestlog"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/tenant"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/ginx"
)

func doJSON[T any](t *testing.T, client *http.Client, method, url, bearer string, body any) (int, ginx.APIEnvelope[T], string) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	rawResp, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var env ginx.APIEnvelope[T]
	if err := json.Unmarshal(rawResp, &env); err != nil {
		t.Fatalf("%s %s decode (%d): %v body=%s", method, url, resp.StatusCode, err, string(rawResp))
	}
	return resp.StatusCode, env, string(rawResp)
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func TestConsoleHTTPRBACAndPrivacyIntegration(t *testing.T) {
	dsn := os.Getenv("HYPERLLM_POSTGRES_DSN")
	if dsn == "" {
		t.Fatal("HYPERLLM_POSTGRES_DSN must be set for integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	redisClient, err := redis.NewClient(ctx, envOrDefault("HYPERLLM_REDIS_ADDR", "127.0.0.1:6379"), os.Getenv("HYPERLLM_REDIS_PASSWORD"), 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = redisClient.Close() })

	kb, err := redis.NewKeyBuilder("itcon" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8])
	if err != nil {
		t.Fatal(err)
	}
	authCache := redis.NewAuthCache(redisClient, kb, 5*time.Minute)
	walletStore := redis.NewWalletStore(redisClient, kb)
	pubsub := redis.NewConfigPubSub(redisClient, kb)

	chClient, err := clickhouse.NewClient(
		envOrDefault("HYPERLLM_CLICKHOUSE_URL", "http://127.0.0.1:8123"),
		envOrDefault("HYPERLLM_CLICKHOUSE_DATABASE", "hyperllm"),
		envOrDefault("HYPERLLM_CLICKHOUSE_USER", "hyperllm"),
		envOrDefault("HYPERLLM_CLICKHOUSE_PASSWORD", "hyperllm"),
	)
	if err != nil {
		t.Fatal(err)
	}

	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	cipher, err := crypto.NewCredentialCipher("v1", base64.StdEncoding.EncodeToString(key), "")
	if err != nil {
		t.Fatal(err)
	}
	hasher := crypto.NewPasswordHasher()

	txMgr := postgres.NewTxManager(pool)
	accountRepo := postgres.NewAccountRepo(txMgr)
	tenantRepo := postgres.NewTenantRepo(txMgr)
	catalogRepo := postgres.NewCatalogRepo(txMgr)
	walletRepo := postgres.NewWalletRepo(txMgr)
	auditRec := audit.NewRecorder(postgres.NewAuditRepo(txMgr))

	authSvc := auth.NewService(auth.NewUserPrincipalStore(txMgr, accountRepo), hasher, cipher, auth.Config{})
	tenantSvc := tenant.NewService(txMgr, accountRepo, tenantRepo, auditRec, hasher, authCache, nil)
	catalogSvc := catalog.NewService(txMgr, catalogRepo, auditRec, cipher, pubsub, nil)
	walletSvc := billing.NewWalletService(txMgr, walletRepo, tenantRepo, auditRec, walletStore, authCache, nil)
	logSvc := requestlog.NewService(tenantRepo, chClient)

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	srv := httptest.NewServer(NewHandler(logger, Dependencies{
		Accounts: accountRepo,
		Auth:     authSvc,
		Tenants:  tenantSvc,
		Catalog:  catalogSvc,
		Wallets:  walletSvc,
		Logs:     logSvc,
	}))
	defer srv.Close()
	httpClient := srv.Client()

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
	ownerEmail := "owner-" + suffix + "@example.com"
	adminEmail := "cadmin-" + suffix + "@example.com"
	memberEmail := "member-" + suffix + "@example.com"
	pass := "ConsolePass123!"
	pwHash, err := hasher.Hash(pass)
	if err != nil {
		t.Fatal(err)
	}

	var ownerUser, adminUser, memberUser domain.UserAccount
	if err := txMgr.WithinTx(ctx, func(q *sqlcdb.Queries) error {
		var txErr error
		ownerUser, txErr = accountRepo.CreateUser(ctx, q, ownerEmail, nil, pwHash)
		if txErr != nil {
			return txErr
		}
		adminUser, txErr = accountRepo.CreateUser(ctx, q, adminEmail, nil, pwHash)
		if txErr != nil {
			return txErr
		}
		memberUser, txErr = accountRepo.CreateUser(ctx, q, memberEmail, nil, pwHash)
		return txErr
	}); err != nil {
		t.Fatal(err)
	}

	var createdWorkspaces []uuid.UUID
	var createdGroups []uuid.UUID
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanCancel()
		userIDs := []uuid.UUID{ownerUser.ID, adminUser.ID, memberUser.ID}
		_, _ = pool.Exec(cleanCtx, `DELETE FROM audit_log WHERE actor_user_id = ANY($1) OR workspace_id = ANY($2)`, userIDs, createdWorkspaces)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM user_session WHERE user_id = ANY($1)`, userIDs)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM downstream_model WHERE group_id = ANY($1)`, createdGroups)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM model_group WHERE id = ANY($1)`, createdGroups)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM api_key WHERE workspace_id = ANY($1)`, createdWorkspaces)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM project WHERE workspace_id = ANY($1)`, createdWorkspaces)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM wallet WHERE workspace_id = ANY($1)`, createdWorkspaces)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM workspace_member WHERE workspace_id = ANY($1)`, createdWorkspaces)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM workspace WHERE id = ANY($1)`, createdWorkspaces)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM user_account WHERE id = ANY($1)`, userIDs)
	})

	loginUser := func(email string) string {
		st, env, _ := doJSON[TokenResponseDTO](t, httpClient, http.MethodPost, srv.URL+"/v1/console/auth/login", "", map[string]string{
			"email":    email,
			"password": pass,
		})
		if st != http.StatusOK {
			t.Fatalf("login %s = %d", email, st)
		}
		return env.Data.AccessToken
	}

	ownerTok := loginUser(ownerEmail)
	adminTok := loginUser(adminEmail)
	memberTok := loginUser(memberEmail)

	// 1. Update Me + Workspace creation (creator auto-added as owner, zdr_enabled immutable)
	newDisp := "Owner Display"
	st, meEnv, _ := doJSON[UserAccountDTO](t, httpClient, http.MethodPatch, srv.URL+"/v1/console/me", ownerTok, map[string]any{
		"display_name": newDisp,
	})
	if st != http.StatusOK || meEnv.Data.DisplayName == nil || *meEnv.Data.DisplayName != newDisp {
		t.Fatalf("PATCH /me = (%d, %+v)", st, meEnv)
	}

	st, wsEnv, _ := doJSON[WorkspaceDTO](t, httpClient, http.MethodPost, srv.URL+"/v1/console/workspaces", ownerTok, map[string]any{
		"name":        "Console WS " + suffix,
		"slug":        "cws-" + suffix,
		"zdr_enabled": true,
	})
	if st != http.StatusCreated || wsEnv.Data.ZDREnabled {
		t.Fatalf("POST /workspaces = (%d, %+v) expected zdr_enabled=false", st, wsEnv)
	}
	wsID := wsEnv.Data.ID
	createdWorkspaces = append(createdWorkspaces, wsID)

	// 2. Owner invites admin by email and member by email.
	st, _, _ = doJSON[WorkspaceMemberDTO](t, httpClient, http.MethodPost, srv.URL+"/v1/console/workspaces/"+wsID.String()+"/members", ownerTok, map[string]any{
		"email": adminEmail,
		"role":  "admin",
	})
	if st != http.StatusCreated {
		t.Fatalf("invite admin = %d", st)
	}
	st, _, _ = doJSON[WorkspaceMemberDTO](t, httpClient, http.MethodPost, srv.URL+"/v1/console/workspaces/"+wsID.String()+"/members", adminTok, map[string]any{
		"email": memberEmail,
		"role":  "member",
	})
	if st != http.StatusCreated {
		t.Fatalf("admin invite member = %d", st)
	}

	// Admin cannot promote member to owner OR demote/remove existing owner -> 403!
	st, forbEnv, _ := doJSON[any](t, httpClient, http.MethodPatch, srv.URL+"/v1/console/workspaces/"+wsID.String()+"/members/"+memberUser.ID.String(), adminTok, map[string]string{"role": "owner"})
	if st != http.StatusForbidden || forbEnv.Code != "forbidden" {
		t.Fatalf("admin promote owner = (%d, %+v), want 403", st, forbEnv)
	}
	st, forbEnv, _ = doJSON[any](t, httpClient, http.MethodDelete, srv.URL+"/v1/console/workspaces/"+wsID.String()+"/members/"+ownerUser.ID.String(), adminTok, nil)
	if st != http.StatusForbidden || forbEnv.Code != "forbidden" {
		t.Fatalf("admin delete owner = (%d, %+v), want 403", st, forbEnv)
	}

	// Member cannot PATCH workspace or list/create API keys -> 403!
	st, _, _ = doJSON[any](t, httpClient, http.MethodPatch, srv.URL+"/v1/console/workspaces/"+wsID.String(), memberTok, map[string]string{"name": "Hack"})
	if st != http.StatusForbidden {
		t.Fatalf("member PATCH /workspaces/:id = %d, want 403", st)
	}

	// 3. Project + API Key creation + plaintext shown + revoke deletes Redis cache.
	st, projEnv, _ := doJSON[ProjectDTO](t, httpClient, http.MethodPost, srv.URL+"/v1/console/workspaces/"+wsID.String()+"/projects", adminTok, map[string]string{
		"name": "App " + suffix,
		"slug": "app-" + suffix,
	})
	if st != http.StatusCreated {
		t.Fatalf("POST /projects = %d", st)
	}
	st, keyForbEnv, _ := doJSON[any](t, httpClient, http.MethodGet, srv.URL+"/v1/console/projects/"+projEnv.Data.ID.String()+"/api-keys", memberTok, nil)
	if st != http.StatusForbidden || keyForbEnv.Code != "forbidden" {
		t.Fatalf("member list api-keys = (%d, %+v), want 403", st, keyForbEnv)
	}
	st, keyResEnv, _ := doJSON[APIKeyCreateResultDTO](t, httpClient, http.MethodPost, srv.URL+"/v1/console/projects/"+projEnv.Data.ID.String()+"/api-keys", adminTok, map[string]string{
		"name": "prod-key",
	})
	if st != http.StatusCreated || !strings.HasPrefix(keyResEnv.Data.Plaintext, "sk-") {
		t.Fatalf("POST /api-keys = (%d, %+v)", st, keyResEnv)
	}
	keyHash := crypto.HashToken(keyResEnv.Data.Plaintext)
	if err := authCache.Set(ctx, keyHash, domain.CachedAPIKey{
		APIKeyID:    keyResEnv.Data.Key.ID,
		WorkspaceID: wsID,
		ProjectID:   projEnv.Data.ID,
	}); err != nil {
		t.Fatal(err)
	}
	st, revEnv, _ := doJSON[APIKeyDTO](t, httpClient, http.MethodPost, srv.URL+"/v1/console/api-keys/"+keyResEnv.Data.Key.ID.String()+"/revoke", adminTok, nil)
	if st != http.StatusOK || revEnv.Data.Status != domain.APIKeyStatusRevoked {
		t.Fatalf("POST /api-keys/:id/revoke = (%d, %+v)", st, revEnv)
	}
	if _, hit, _ := authCache.Get(ctx, keyHash); hit {
		t.Fatal("expected revoked API key auth cache entry to be invalidated")
	}

	// 4. Unprovisioned wallet returns 404.
	st, walMissingEnv, _ := doJSON[any](t, httpClient, http.MethodGet, srv.URL+"/v1/console/workspaces/"+wsID.String()+"/wallet", memberTok, nil)
	if st != http.StatusNotFound || walMissingEnv.Code != "not_found" {
		t.Fatalf("GET unprovisioned wallet = (%d, %+v), want 404", st, walMissingEnv)
	}

	// 5. Catalog models endpoint returns active downstream model with model_group name.
	grp, err := catalogSvc.CreateModelGroup(ctx, catalog.Actor{}, "grp-"+suffix, nil, domain.RoutingPriorityWeighted)
	if err != nil {
		t.Fatal(err)
	}
	createdGroups = append(createdGroups, grp.ID)
	dmName := "gpt-console-" + suffix
	dm, err := catalogSvc.CreateDownstreamModel(ctx, catalog.Actor{}, grp.ID, dmName, nil, []byte(`{"streaming":true}`))
	if err != nil {
		t.Fatal(err)
	}
	st, modelsEnv, _ := doJSON[[]ConsoleModelDTO](t, httpClient, http.MethodGet, srv.URL+"/v1/console/models", memberTok, nil)
	if st != http.StatusOK {
		t.Fatalf("GET /models = %d", st)
	}
	foundModel := false
	for _, m := range modelsEnv.Data {
		if m.ID == dm.ID && m.ModelGroup == grp.Name {
			foundModel = true
		}
	}
	if !foundModel {
		t.Fatalf("expected active downstream model %s in %+v", dmName, modelsEnv.Data)
	}
	st, singleModelEnv, _ := doJSON[ConsoleModelDTO](t, httpClient, http.MethodGet, srv.URL+"/v1/console/models/"+dmName, memberTok, nil)
	if st != http.StatusOK || singleModelEnv.Data.ModelGroup != grp.Name {
		t.Fatalf("GET /models/:name = (%d, %+v)", st, singleModelEnv)
	}

	// 6. Request Logs endpoint omits provider_id, provider_model, wallet_id, and archive pointers.
	reqID := uuid.New()
	provID := uuid.New()
	provModel := "secret-upstream-deployment"
	walID := uuid.New()
	archBucket := "hyperllm-archive"
	archKey := "standard/dt=2026-12-30/gw-1.seg"
	now := time.Now().UTC().Truncate(time.Millisecond)
	if err := chClient.InsertRequestLogs(ctx, []kafka.RequestLogEvent{{
		RequestID:         reqID,
		OccurredAt:        now,
		WorkspaceID:       wsID,
		ProjectID:         &projEnv.Data.ID,
		APIKeyID:          &keyResEnv.Data.Key.ID,
		WalletID:          &walID,
		InboundProtocol:   "openai_chat",
		Model:             dmName,
		ProviderID:        &provID,
		ProviderModel:     &provModel,
		StatusCode:        200,
		Outcome:           "success",
		DurationMs:        12,
		Amount:            "0.00100000",
		RetentionTier:     "standard",
		ArchiveBucket:     &archBucket,
		ArchiveKey:        &archKey,
		ArchiveOffset:     10,
		ArchiveLength:     100,
		RequestArchiveKey: &archKey,
	}}); err != nil {
		t.Fatal(err)
	}
	st, logsEnv, rawLogs := doJSON[ginx.PageResult[ConsoleRequestLogDTO]](t, httpClient, http.MethodGet, srv.URL+"/v1/console/workspaces/"+wsID.String()+"/request-logs?limit=10", memberTok, nil)
	if st != http.StatusOK || len(logsEnv.Data.Items) != 1 {
		t.Fatalf("GET /request-logs = (%d, %+v)", st, logsEnv)
	}
	for _, forbidden := range []string{"provider_id", "provider_model", "wallet_id", "archive_key", provModel} {
		if strings.Contains(rawLogs, forbidden) {
			t.Fatalf("console request-logs leaked %q in body: %s", forbidden, rawLogs)
		}
	}
}
