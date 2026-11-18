//go:build integration

package adminhttp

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
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/archive"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/clickhouse"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/kafka"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/redis"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/audit"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/auth"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/billing"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/catalog"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/payload"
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

func TestAdminHTTPControlPlaneIntegration(t *testing.T) {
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

	kb, err := redis.NewKeyBuilder("itadm" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8])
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

	s3Store, err := archive.NewS3ObjectStore(ctx, archive.S3Config{
		Endpoint:  envOrDefault("HYPERLLM_ARCHIVE_ENDPOINT", "http://127.0.0.1:9000"),
		Region:    envOrDefault("HYPERLLM_ARCHIVE_REGION", "us-east-1"),
		AccessKey: envOrDefault("HYPERLLM_ARCHIVE_ACCESS_KEY", "hyperllm"),
		SecretKey: envOrDefault("HYPERLLM_ARCHIVE_SECRET_KEY", "hyperllm-secret"),
	})
	if err != nil {
		t.Fatal(err)
	}
	archiveBucket := envOrDefault("HYPERLLM_ARCHIVE_BUCKET", "hyperllm-archive")
	if err := s3Store.EnsureBucketAndLifecycle(ctx, archiveBucket); err != nil {
		t.Fatal(err)
	}
	archReader, err := archive.NewReader(s3Store)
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

	authSvc := auth.NewService(auth.NewAdminPrincipalStore(txMgr, accountRepo), hasher, cipher, auth.Config{})
	tenantSvc := tenant.NewService(txMgr, accountRepo, tenantRepo, auditRec, hasher, authCache, nil)
	catalogSvc := catalog.NewService(txMgr, catalogRepo, auditRec, cipher, pubsub, nil)
	walletSvc := billing.NewWalletService(txMgr, walletRepo, tenantRepo, auditRec, walletStore, authCache, nil)
	logSvc := requestlog.NewService(tenantRepo, chClient)
	payloadSvc := payload.NewService(tenantRepo, chClient, archReader, auditRec)

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	srv := httptest.NewServer(NewHandler(logger, Dependencies{
		Accounts: accountRepo,
		Auth:     authSvc,
		Tenants:  tenantSvc,
		Catalog:  catalogSvc,
		Wallets:  walletSvc,
		Logs:     logSvc,
		Payloads: payloadSvc,
		Audit:    auditRec,
	}))
	defer srv.Close()
	httpClient := srv.Client()

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
	superEmail := "super-" + suffix + "@example.com"
	superPass := "Sup3rS3cret!!"
	pwHash, err := hasher.Hash(superPass)
	if err != nil {
		t.Fatal(err)
	}
	var superAdmin domain.AdminAccount
	if err := txMgr.WithinTx(ctx, func(q *sqlcdb.Queries) error {
		var txErr error
		superAdmin, txErr = accountRepo.CreateAdmin(ctx, q, superEmail, nil, domain.AdminRoleSuperAdmin, pwHash)
		return txErr
	}); err != nil {
		t.Fatal(err)
	}

	var createdIDs struct {
		adminIDs     []uuid.UUID
		userIDs      []uuid.UUID
		workspaceIDs []uuid.UUID
		providerIDs  []uuid.UUID
		groupIDs     []uuid.UUID
	}
	createdIDs.adminIDs = append(createdIDs.adminIDs, superAdmin.ID)
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanCancel()
		_, _ = pool.Exec(cleanCtx, `DELETE FROM audit_log WHERE actor_admin_id = ANY($1) OR workspace_id = ANY($2)`, createdIDs.adminIDs, createdIDs.workspaceIDs)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM admin_session WHERE admin_id = ANY($1)`, createdIDs.adminIDs)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM user_session WHERE user_id = ANY($1)`, createdIDs.userIDs)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM route WHERE provider_model_id IN (SELECT id FROM provider_model WHERE provider_id = ANY($1))`, createdIDs.providerIDs)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM downstream_model WHERE group_id = ANY($1)`, createdIDs.groupIDs)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM model_group WHERE id = ANY($1)`, createdIDs.groupIDs)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM provider_model WHERE provider_id = ANY($1)`, createdIDs.providerIDs)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM provider WHERE id = ANY($1)`, createdIDs.providerIDs)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM wallet_adjustment WHERE workspace_id = ANY($1)`, createdIDs.workspaceIDs)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM wallet WHERE workspace_id = ANY($1)`, createdIDs.workspaceIDs)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM project WHERE workspace_id = ANY($1)`, createdIDs.workspaceIDs)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM workspace_member WHERE workspace_id = ANY($1)`, createdIDs.workspaceIDs)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM workspace WHERE id = ANY($1)`, createdIDs.workspaceIDs)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM user_account WHERE id = ANY($1)`, createdIDs.userIDs)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM admin_account WHERE id = ANY($1)`, createdIDs.adminIDs)
	})

	// 1. Login + Me
	st, tokEnv, _ := doJSON[TokenResponseDTO](t, httpClient, http.MethodPost, srv.URL+"/v1/admin/auth/login", "", map[string]string{
		"email":    superEmail,
		"password": superPass,
	})
	if st != http.StatusOK || tokEnv.Data.AccessToken == "" {
		t.Fatalf("admin login = (%d, %+v)", st, tokEnv)
	}
	superToken := tokEnv.Data.AccessToken

	st, meEnv, _ := doJSON[AdminAccountDTO](t, httpClient, http.MethodGet, srv.URL+"/v1/admin/admins/me", superToken, nil)
	if st != http.StatusOK || meEnv.Data.Email != superEmail || meEnv.Data.Role != domain.AdminRoleSuperAdmin {
		t.Fatalf("GET /admins/me = (%d, %+v)", st, meEnv)
	}

	// 2. Create normal admin & enforce RequireSuperAdmin -> 403
	normEmail := "norm-" + suffix + "@example.com"
	normPass := "NormPass123!"
	st, normEnv, _ := doJSON[AdminAccountDTO](t, httpClient, http.MethodPost, srv.URL+"/v1/admin/admins", superToken, map[string]any{
		"email":    normEmail,
		"role":     "admin",
		"password": normPass,
	})
	if st != http.StatusCreated {
		t.Fatalf("POST /admins = (%d, %+v)", st, normEnv)
	}
	createdIDs.adminIDs = append(createdIDs.adminIDs, normEnv.Data.ID)

	st, normTokEnv, _ := doJSON[TokenResponseDTO](t, httpClient, http.MethodPost, srv.URL+"/v1/admin/auth/login", "", map[string]string{
		"email":    normEmail,
		"password": normPass,
	})
	if st != http.StatusOK {
		t.Fatalf("normal admin login = %d", st)
	}
	normToken := normTokEnv.Data.AccessToken

	st, forbEnv, _ := doJSON[any](t, httpClient, http.MethodPost, srv.URL+"/v1/admin/admins", normToken, map[string]any{
		"email":    "blocked-" + suffix + "@example.com",
		"role":     "admin",
		"password": "BlockedPass123!",
	})
	if st != http.StatusForbidden || forbEnv.Code != "forbidden" {
		t.Fatalf("normal admin POST /admins = (%d, %+v), want 403", st, forbEnv)
	}

	// 3. Create User + Workspace + by-user route + Member + Project
	userEmail := "user-" + suffix + "@example.com"
	st, userEnv, _ := doJSON[UserAccountDTO](t, httpClient, http.MethodPost, srv.URL+"/v1/admin/users", normToken, map[string]any{
		"email":    userEmail,
		"password": "UserPass123!",
	})
	if st != http.StatusCreated {
		t.Fatalf("POST /users = (%d, %+v)", st, userEnv)
	}
	createdIDs.userIDs = append(createdIDs.userIDs, userEnv.Data.ID)

	st, wsEnv, _ := doJSON[WorkspaceDTO](t, httpClient, http.MethodPost, srv.URL+"/v1/admin/workspaces", normToken, map[string]any{
		"name":          "WS " + suffix,
		"slug":          "ws-" + suffix,
		"owner_user_id": userEnv.Data.ID,
		"zdr_enabled":   false,
	})
	if st != http.StatusCreated {
		t.Fatalf("POST /workspaces = (%d, %+v)", st, wsEnv)
	}
	wsID := wsEnv.Data.ID
	createdIDs.workspaceIDs = append(createdIDs.workspaceIDs, wsID)

	// Verify /workspaces/by-user/:user_id AND /workspaces/:id do not collide.
	st, byUserEnv, _ := doJSON[[]WorkspaceDTO](t, httpClient, http.MethodGet, srv.URL+"/v1/admin/workspaces/by-user/"+userEnv.Data.ID.String(), normToken, nil)
	if st != http.StatusOK || len(byUserEnv.Data) != 1 || byUserEnv.Data[0].ID != wsID {
		t.Fatalf("GET /workspaces/by-user = (%d, %+v)", st, byUserEnv)
	}
	st, getWSEnv, _ := doJSON[WorkspaceDTO](t, httpClient, http.MethodGet, srv.URL+"/v1/admin/workspaces/"+wsID.String(), normToken, nil)
	if st != http.StatusOK || getWSEnv.Data.ID != wsID {
		t.Fatalf("GET /workspaces/:id = (%d, %+v)", st, getWSEnv)
	}

	// Removing last owner must return 422.
	st, lastOwnerEnv, _ := doJSON[any](t, httpClient, http.MethodDelete, srv.URL+"/v1/admin/workspaces/"+wsID.String()+"/members/"+userEnv.Data.ID.String(), normToken, nil)
	if st != http.StatusUnprocessableEntity || lastOwnerEnv.Code != "unprocessable_entity" {
		t.Fatalf("delete last owner = (%d, %+v), want 422", st, lastOwnerEnv)
	}

	// 4. Provider secret must never appear in JSON response.
	secretKey := "sk-upstream-secret-" + suffix
	st, provEnv, provRaw := doJSON[ProviderDTO](t, httpClient, http.MethodPost, srv.URL+"/v1/admin/providers", normToken, map[string]any{
		"name":       "prov-" + suffix,
		"base_url":   "https://api.openai.com/v1/",
		"credential": secretKey,
	})
	if st != http.StatusCreated || !provEnv.Data.HasCredential || strings.Contains(provRaw, secretKey) {
		t.Fatalf("POST /providers = (%d, has=%v) leaked=%v", st, provEnv.Data.HasCredential, strings.Contains(provRaw, secretKey))
	}
	createdIDs.providerIDs = append(createdIDs.providerIDs, provEnv.Data.ID)

	// 5. Wallet + Adjustment + Archive Payload audit log check.
	st, walEnv, _ := doJSON[WalletDTO](t, httpClient, http.MethodPost, srv.URL+"/v1/admin/workspaces/"+wsID.String()+"/wallet", normToken, map[string]string{
		"currency": "USD",
	})
	if st != http.StatusCreated || walEnv.Data.Balance != "0.00000000" {
		t.Fatalf("POST /wallet = (%d, %+v)", st, walEnv)
	}
	st, adjEnv, _ := doJSON[WalletAdjustmentDTO](t, httpClient, http.MethodPost, srv.URL+"/v1/admin/workspaces/"+wsID.String()+"/wallet/adjustments", normToken, map[string]any{
		"direction":       "credit",
		"amount":          "12.50000000",
		"idempotency_key": "idem-" + suffix,
		"reason":          "initial topup",
	})
	if st != http.StatusCreated || adjEnv.Data.BalanceAfter != "12.50000000" {
		t.Fatalf("POST /wallet/adjustments = (%d, %+v)", st, adjEnv)
	}

	projSt, projEnv, _ := doJSON[ProjectDTO](t, httpClient, http.MethodPost, srv.URL+"/v1/admin/workspaces/"+wsID.String()+"/projects", normToken, map[string]string{
		"name": "Proj " + suffix,
		"slug": "proj-" + suffix,
	})
	if projSt != http.StatusCreated {
		t.Fatalf("POST /projects = %d", projSt)
	}

	archiver, err := archive.NewArchiver(true, archiveBucket, "it-admin-"+suffix, t.TempDir(), s3Store, logger)
	if err != nil {
		t.Fatal(err)
	}
	reqID := uuid.New()
	reqCh := archiver.ArchiveRequestBody(domain.RetentionStandard, []byte(`{"hello":"req"}`))
	metaCh := archiver.ArchiveMetadata(domain.RetentionStandard, archive.RequestArchivePayload{
		RequestID:        reqID,
		InboundProtocol:  "openai_chat",
		UpstreamProtocol: "openai_chat",
		Model:            "gpt-5",
		Response: archive.ArchivedResponse{
			Text:         "hello resp",
			FinishReason: "stop",
		},
	})
	reqPtr := <-reqCh
	metaPtr := <-metaCh
	if reqPtr == nil || metaPtr == nil {
		t.Fatalf("expected non-nil archive pointers: req=%v meta=%v", reqPtr, metaPtr)
	}
	if err := archiver.Close(ctx); err != nil {
		t.Fatal(err)
	}

	upstreamProto := "openai_chat"
	respSource := "upstream"
	now := time.Now().UTC().Truncate(time.Millisecond)
	projID := projEnv.Data.ID
	apiKeyID := uuid.New()
	walletID := walEnv.Data.ID
	if err := chClient.InsertRequestLogs(ctx, []kafka.RequestLogEvent{{
		RequestID:                  reqID,
		OccurredAt:                 now,
		WorkspaceID:                wsID,
		ProjectID:                  &projID,
		APIKeyID:                   &apiKeyID,
		WalletID:                   &walletID,
		InboundProtocol:            "openai_chat",
		UpstreamProtocol:           &upstreamProto,
		Model:                      "gpt-5",
		StatusCode:                 200,
		Outcome:                    "success",
		DurationMs:                 25,
		UsageSource:                &respSource,
		Amount:                     "0.00000000",
		RetentionTier:              string(domain.RetentionStandard),
		ArchiveBucket:              &archiveBucket,
		ArchiveKey:                 &metaPtr.Key,
		ArchiveOffset:              uint64(metaPtr.Offset),
		ArchiveLength:              metaPtr.Length,
		ArchiveRecordOffset:        metaPtr.RecordOffset,
		ArchiveRecordLength:        metaPtr.RecordLength,
		RequestArchiveKey:          &reqPtr.Key,
		RequestArchiveOffset:       uint64(reqPtr.Offset),
		RequestArchiveLength:       reqPtr.Length,
		RequestArchiveRecordOffset: reqPtr.RecordOffset,
		RequestArchiveRecordLength: reqPtr.RecordLength,
	}}); err != nil {
		t.Fatal(err)
	}

	st, logsEnv, _ := doJSON[ginx.PageResult[AdminRequestLogDTO]](t, httpClient, http.MethodGet, srv.URL+"/v1/admin/workspaces/"+wsID.String()+"/request-logs?limit=10", normToken, nil)
	if st != http.StatusOK || len(logsEnv.Data.Items) != 1 || !logsEnv.Data.Items[0].HasArchive {
		t.Fatalf("GET /request-logs = (%d, %+v)", st, logsEnv)
	}
	st, plEnv, _ := doJSON[archive.RequestArchivePayload](t, httpClient, http.MethodGet, srv.URL+"/v1/admin/workspaces/"+wsID.String()+"/request-logs/"+reqID.String()+"/payload", normToken, nil)
	if st != http.StatusOK || plEnv.Data.RequestBody == nil || *plEnv.Data.RequestBody != `{"hello":"req"}` || plEnv.Data.Response.Text != "hello resp" {
		t.Fatalf("GET /payload = (%d, %+v)", st, plEnv.Data)
	}

	st, auditEnv, _ := doJSON[ginx.PageResult[AuditLogDTO]](t, httpClient, http.MethodGet, srv.URL+"/v1/admin/audit-logs?actor_type=admin&actor_id="+normEnv.Data.ID.String()+"&limit=20", normToken, nil)
	if st != http.StatusOK {
		t.Fatalf("GET /audit-logs = %d", st)
	}
	foundViewPayload := false
	for _, item := range auditEnv.Data.Items {
		if item.Action == "view_payload" && item.ObjectID == reqID.String() {
			foundViewPayload = true
		}
	}
	if !foundViewPayload {
		t.Fatalf("expected view_payload audit entry for %s in %+v", reqID, auditEnv.Data.Items)
	}
}
