//go:build integration

package e2e_test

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
	"github.com/prometheus/client_golang/prometheus"

	"github.com/MalteseMX/HyperLLM/backend/internal/crypto"
	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/pipeline"
	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/router"
	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/snapshot"
	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/upstream"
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
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/adminhttp"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/consolehttp"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/gatewayhttp"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/ginx"
	"github.com/MalteseMX/HyperLLM/backend/internal/worker"
)

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func doEnvelope[T any](t *testing.T, client *http.Client, method, url, bearer string, body any) (int, ginx.APIEnvelope[T], string) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, r)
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
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var env ginx.APIEnvelope[T]
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("%s %s decode (%d): %v body=%s", method, url, resp.StatusCode, err, string(raw))
	}
	return resp.StatusCode, env, string(raw)
}

func TestFullChainControlPlaneGatewayWorkerClickHouseRustFS(t *testing.T) {
	dsn := os.Getenv("HYPERLLM_POSTGRES_DSN")
	if dsn == "" {
		t.Fatal("HYPERLLM_POSTGRES_DSN must be set for integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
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

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	kb, err := redis.NewKeyBuilder("ite2e" + suffix)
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
	if err := chClient.Ping(ctx); err != nil {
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
	archBucket := envOrDefault("HYPERLLM_ARCHIVE_BUCKET", "hyperllm-archive")
	if err := s3Store.EnsureBucketAndLifecycle(ctx, archBucket); err != nil {
		t.Fatal(err)
	}
	archReader, err := archive.NewReader(s3Store)
	if err != nil {
		t.Fatal(err)
	}

	brokersRaw := envOrDefault("HYPERLLM_KAFKA_BROKERS", "127.0.0.1:29092")
	brokers := strings.Split(brokersRaw, ",")
	producer, err := kafka.NewProducer(brokers)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(producer.Close)

	key := make([]byte, 32)
	_, _ = rand.Read(key)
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
	gatewayRepo := postgres.NewGatewayRepo(txMgr)
	auditRec := audit.NewRecorder(postgres.NewAuditRepo(txMgr))

	adminAuthSvc := auth.NewService(auth.NewAdminPrincipalStore(txMgr, accountRepo), hasher, cipher, auth.Config{})
	userAuthSvc := auth.NewService(auth.NewUserPrincipalStore(txMgr, accountRepo), hasher, cipher, auth.Config{})
	tenantSvc := tenant.NewService(txMgr, accountRepo, tenantRepo, auditRec, hasher, authCache, nil)
	catalogSvc := catalog.NewService(txMgr, catalogRepo, auditRec, cipher, pubsub, nil)
	walletSvc := billing.NewWalletService(txMgr, walletRepo, tenantRepo, auditRec, walletStore, authCache, nil)
	logSvc := requestlog.NewService(tenantRepo, chClient)
	payloadSvc := payload.NewService(tenantRepo, chClient, archReader, auditRec)

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	adminSrv := httptest.NewServer(adminhttp.NewHandler(logger, adminhttp.Dependencies{
		Accounts: accountRepo,
		Auth:     adminAuthSvc,
		Tenants:  tenantSvc,
		Catalog:  catalogSvc,
		Wallets:  walletSvc,
		Logs:     logSvc,
		Payloads: payloadSvc,
		Audit:    auditRec,
	}))
	defer adminSrv.Close()

	consoleSrv := httptest.NewServer(consolehttp.NewHandler(logger, consolehttp.Dependencies{
		Accounts: accountRepo,
		Auth:     userAuthSvc,
		Tenants:  tenantSvc,
		Catalog:  catalogSvc,
		Wallets:  walletSvc,
		Logs:     logSvc,
	}))
	defer consoleSrv.Close()

	// Mock upstreams: Priority 1 returns 503 to verify pre-header failover; Priority 2 handles Anthropic SSE & sync!
	up1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":{"message":"upstream 1 overloaded"}}`, http.StatusServiceUnavailable)
	}))
	defer up1.Close()

	up2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "sk-e2e-upstream-secret" {
			http.Error(w, "bad upstream path or missing x-api-key", http.StatusBadRequest)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		if strings.Contains(string(raw), `"stream":true`) {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			fl := w.(http.Flusher)
			_, _ = w.Write([]byte("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"m_e2e_1\",\"model\":\"claude-e2e\",\"usage\":{\"input_tokens\":1000,\"cache_read_input_tokens\":0,\"cache_creation_input_tokens\":0,\"output_tokens\":1}}}\n\n"))
			_, _ = w.Write([]byte("event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n"))
			_, _ = w.Write([]byte("event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"E2E failover \xe4\xb8\xad\xe6\x96\x87\"}}\n\n"))
			fl.Flush()
			_, _ = w.Write([]byte("event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n"))
			_, _ = w.Write([]byte("event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":500}}\n\n"))
			_, _ = w.Write([]byte("event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"))
			fl.Flush()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id":"m_e2e_sync",
			"type":"message",
			"role":"assistant",
			"model":"claude-e2e",
			"content":[{"type":"text","text":"E2E sync response"}],
			"stop_reason":"end_turn",
			"usage":{"input_tokens":1000,"cache_read_input_tokens":0,"cache_creation_input_tokens":0,"output_tokens":500}
		}`))
	}))
	defer up2.Close()

	// Setup admin + clean DB fixtures on exit.
	adminEmail := "e2eadm-" + suffix + "@example.com"
	adminPass := "AdminPass123!"
	admHash, _ := hasher.Hash(adminPass)
	var admAcc domain.AdminAccount
	if err := txMgr.WithinTx(ctx, func(q *sqlcdb.Queries) error {
		var txErr error
		admAcc, txErr = accountRepo.CreateAdmin(ctx, q, adminEmail, nil, domain.AdminRoleSuperAdmin, admHash)
		return txErr
	}); err != nil {
		t.Fatal(err)
	}

	var cleanup struct {
		wsIDs    []uuid.UUID
		userIDs  []uuid.UUID
		provIDs  []uuid.UUID
		groupIDs []uuid.UUID
		priceIDs []uuid.UUID
	}
	t.Cleanup(func() {
		cCtx, cCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cCancel()
		_, _ = pool.Exec(cCtx, `DELETE FROM audit_log WHERE actor_admin_id = $1 OR actor_user_id = ANY($2) OR workspace_id = ANY($3)`, admAcc.ID, cleanup.userIDs, cleanup.wsIDs)
		_, _ = pool.Exec(cCtx, `DELETE FROM admin_session WHERE admin_id = $1`, admAcc.ID)
		_, _ = pool.Exec(cCtx, `DELETE FROM user_session WHERE user_id = ANY($1)`, cleanup.userIDs)
		_, _ = pool.Exec(cCtx, `DELETE FROM price_version WHERE id = ANY($1)`, cleanup.priceIDs)
		_, _ = pool.Exec(cCtx, `DELETE FROM route WHERE provider_model_id IN (SELECT id FROM provider_model WHERE provider_id = ANY($1))`, cleanup.provIDs)
		_, _ = pool.Exec(cCtx, `DELETE FROM downstream_model WHERE group_id = ANY($1)`, cleanup.groupIDs)
		_, _ = pool.Exec(cCtx, `DELETE FROM model_group WHERE id = ANY($1)`, cleanup.groupIDs)
		_, _ = pool.Exec(cCtx, `DELETE FROM provider_model WHERE provider_id = ANY($1)`, cleanup.provIDs)
		_, _ = pool.Exec(cCtx, `DELETE FROM provider WHERE id = ANY($1)`, cleanup.provIDs)
		_, _ = pool.Exec(cCtx, `DELETE FROM api_key WHERE workspace_id = ANY($1)`, cleanup.wsIDs)
		_, _ = pool.Exec(cCtx, `DELETE FROM project WHERE workspace_id = ANY($1)`, cleanup.wsIDs)
		_, _ = pool.Exec(cCtx, `DELETE FROM wallet_adjustment WHERE workspace_id = ANY($1)`, cleanup.wsIDs)
		_, _ = pool.Exec(cCtx, `DELETE FROM wallet WHERE workspace_id = ANY($1)`, cleanup.wsIDs)
		_, _ = pool.Exec(cCtx, `DELETE FROM workspace_member WHERE workspace_id = ANY($1)`, cleanup.wsIDs)
		_, _ = pool.Exec(cCtx, `DELETE FROM workspace WHERE id = ANY($1)`, cleanup.wsIDs)
		_, _ = pool.Exec(cCtx, `DELETE FROM user_account WHERE id = ANY($1)`, cleanup.userIDs)
		_, _ = pool.Exec(cCtx, `DELETE FROM admin_account WHERE id = $1`, admAcc.ID)
	})

	hc := adminSrv.Client()
	st, admLoginEnv, _ := doEnvelope[struct {
		AccessToken string `json:"access_token"`
	}](t, hc, http.MethodPost, adminSrv.URL+"/v1/admin/auth/login", "", map[string]string{"email": adminEmail, "password": adminPass})
	if st != 200 {
		t.Fatalf("admin login = %d", st)
	}
	admTok := admLoginEnv.Data.AccessToken

	// Create User + ZDR Workspace + Wallet (+50 USD).
	userEmail := "e2eusr-" + suffix + "@example.com"
	userPass := "UserPass123!"
	st, usrEnv, _ := doEnvelope[struct {
		ID uuid.UUID `json:"id"`
	}](t, hc, http.MethodPost, adminSrv.URL+"/v1/admin/users", admTok, map[string]string{"email": userEmail, "password": userPass})
	if st != 201 {
		t.Fatalf("create user = %d", st)
	}
	cleanup.userIDs = append(cleanup.userIDs, usrEnv.Data.ID)

	st, wsEnv, _ := doEnvelope[struct {
		ID uuid.UUID `json:"id"`
	}](t, hc, http.MethodPost, adminSrv.URL+"/v1/admin/workspaces", admTok, map[string]any{
		"name":          "E2E WS " + suffix,
		"slug":          "e2e-ws-" + suffix,
		"owner_user_id": usrEnv.Data.ID,
		"zdr_enabled":   true,
	})
	if st != 201 {
		t.Fatalf("create ws = %d", st)
	}
	wsID := wsEnv.Data.ID
	cleanup.wsIDs = append(cleanup.wsIDs, wsID)

	st, walEnv, _ := doEnvelope[struct {
		ID uuid.UUID `json:"id"`
	}](t, hc, http.MethodPost, adminSrv.URL+"/v1/admin/workspaces/"+wsID.String()+"/wallet", admTok, map[string]string{"currency": "USD"})
	if st != 201 {
		t.Fatalf("create wallet = %d", st)
	}
	st, _, _ = doEnvelope[any](t, hc, http.MethodPost, adminSrv.URL+"/v1/admin/workspaces/"+wsID.String()+"/wallet/adjustments", admTok, map[string]any{
		"direction":       "credit",
		"amount":          "50.00000000",
		"idempotency_key": "e2e-topup-" + suffix,
	})
	if st != 201 {
		t.Fatalf("adjust wallet = %d", st)
	}

	// Create Catalog: 2 Providers -> 2 ProviderModels -> ModelGroup -> DownstreamModel -> 2 Routes -> PriceVersion ($10/1M in, $20/1M out).
	st, p1Env, _ := doEnvelope[struct {
		ID uuid.UUID `json:"id"`
	}](t, hc, http.MethodPost, adminSrv.URL+"/v1/admin/providers", admTok, map[string]any{
		"name":     "p1-" + suffix,
		"base_url": up1.URL + "/v1",
	})
	if st != 201 {
		t.Fatalf("create p1 = %d", st)
	}
	cleanup.provIDs = append(cleanup.provIDs, p1Env.Data.ID)

	st, p2Env, _ := doEnvelope[struct {
		ID uuid.UUID `json:"id"`
	}](t, hc, http.MethodPost, adminSrv.URL+"/v1/admin/providers", admTok, map[string]any{
		"name":       "p2-" + suffix,
		"base_url":   up2.URL + "/v1",
		"credential": "sk-e2e-upstream-secret",
	})
	if st != 201 {
		t.Fatalf("create p2 = %d", st)
	}
	cleanup.provIDs = append(cleanup.provIDs, p2Env.Data.ID)

	st, pm1Env, _ := doEnvelope[struct {
		ID uuid.UUID `json:"id"`
	}](t, hc, http.MethodPost, adminSrv.URL+"/v1/admin/providers/"+p1Env.Data.ID.String()+"/models", admTok, map[string]any{
		"upstream_model": "broken-chat",
		"protocol":       "openai_chat",
	})
	if st != 201 {
		t.Fatalf("create pm1 = %d", st)
	}
	st, pm2Env, _ := doEnvelope[struct {
		ID uuid.UUID `json:"id"`
	}](t, hc, http.MethodPost, adminSrv.URL+"/v1/admin/providers/"+p2Env.Data.ID.String()+"/models", admTok, map[string]any{
		"upstream_model": "claude-e2e",
		"protocol":       "anthropic_messages",
	})
	if st != 201 {
		t.Fatalf("create pm2 = %d", st)
	}

	st, grpEnv, _ := doEnvelope[struct {
		ID uuid.UUID `json:"id"`
	}](t, hc, http.MethodPost, adminSrv.URL+"/v1/admin/model-groups", admTok, map[string]any{
		"name":             "grp-e2e-" + suffix,
		"routing_strategy": "priority_weighted",
	})
	if st != 201 {
		t.Fatalf("create group = %d", st)
	}
	cleanup.groupIDs = append(cleanup.groupIDs, grpEnv.Data.ID)

	dsModelName := "gpt-e2e-" + suffix
	st, dmEnv, _ := doEnvelope[struct {
		ID uuid.UUID `json:"id"`
	}](t, hc, http.MethodPost, adminSrv.URL+"/v1/admin/model-groups/"+grpEnv.Data.ID.String()+"/downstream-models", admTok, map[string]any{
		"name": dsModelName,
	})
	if st != 201 {
		t.Fatalf("create downstream model = %d", st)
	}
	st, _, _ = doEnvelope[any](t, hc, http.MethodPost, adminSrv.URL+"/v1/admin/downstream-models/"+dmEnv.Data.ID.String()+"/routes", admTok, map[string]any{
		"provider_model_id": pm1Env.Data.ID,
		"priority":          1,
		"weight":            10,
	})
	if st != 201 {
		t.Fatalf("create route 1 = %d", st)
	}
	st, _, _ = doEnvelope[any](t, hc, http.MethodPost, adminSrv.URL+"/v1/admin/downstream-models/"+dmEnv.Data.ID.String()+"/routes", admTok, map[string]any{
		"provider_model_id": pm2Env.Data.ID,
		"priority":          2,
		"weight":            10,
	})
	if st != 201 {
		t.Fatalf("create route 2 = %d", st)
	}

	st, priceEnv, _ := doEnvelope[struct {
		ID uuid.UUID `json:"id"`
	}](t, hc, http.MethodPost, adminSrv.URL+"/v1/admin/price-versions", admTok, map[string]any{
		"scope":               "downstream",
		"downstream_model_id": dmEnv.Data.ID,
		"currency":            "USD",
		"input_per_million":   "10.00000000",
		"output_per_million":  "20.00000000",
		"effective_at":        time.Now().UTC().Add(-time.Minute),
	})
	if st != 201 {
		t.Fatalf("create price = %d", st)
	}
	cleanup.priceIDs = append(cleanup.priceIDs, priceEnv.Data.ID)

	// Console User creates Project + API Key.
	st, usrLoginEnv, _ := doEnvelope[struct {
		AccessToken string `json:"access_token"`
	}](t, hc, http.MethodPost, consoleSrv.URL+"/v1/console/auth/login", "", map[string]string{"email": userEmail, "password": userPass})
	if st != 200 {
		t.Fatalf("user login = %d", st)
	}
	usrTok := usrLoginEnv.Data.AccessToken

	st, projEnv, _ := doEnvelope[struct {
		ID uuid.UUID `json:"id"`
	}](t, hc, http.MethodPost, consoleSrv.URL+"/v1/console/workspaces/"+wsID.String()+"/projects", usrTok, map[string]string{
		"name": "E2E Proj",
		"slug": "e2e-proj-" + suffix,
	})
	if st != 201 {
		t.Fatalf("create project = %d", st)
	}
	st, keyResEnv, _ := doEnvelope[struct {
		Plaintext string `json:"plaintext"`
	}](t, hc, http.MethodPost, consoleSrv.URL+"/v1/console/projects/"+projEnv.Data.ID.String()+"/api-keys", usrTok, map[string]string{"name": "e2e-key"})
	if st != 201 || !strings.HasPrefix(keyResEnv.Data.Plaintext, "sk-") {
		t.Fatalf("create api key = (%d, %+v)", st, keyResEnv)
	}
	apiKey := keyResEnv.Data.Plaintext

	// Boot Gateway (Snapshot + Billing + RustFS Archiver + Kafka Producer + Pipeline).
	snapStore := snapshot.NewStore(gatewayRepo, cipher, logger)
	if err := snapStore.LoadOnce(ctx); err != nil {
		t.Fatal(err)
	}
	wal, err := billing.NewBillingWAL(t.TempDir(), 1000, logger)
	if err != nil {
		t.Fatal(err)
	}
	archiver, err := archive.NewArchiver(true, archBucket, "e2e-gw-"+suffix, t.TempDir(), s3Store, logger)
	if err != nil {
		t.Fatal(err)
	}
	gwBilling := billing.NewGatewayService(walletStore, walletRepo, producer, wal, 0, logger)
	promReg := prometheus.NewRegistry()
	gwHandler := gatewayhttp.NewHandler(gatewayhttp.Dependencies{
		Pipeline: pipeline.New(pipeline.Dependencies{
			Snapshot: snapStore,
			Selector: router.NewSelector(nil, nil, nil),
			Auth:     pipeline.NewAuthenticator(authCache, gatewayRepo, logger),
			Billing:  gwBilling,
			Upstream: upstream.NewClient(upstream.Config{}),
			Archiver: archiver,
			Producer: producer,
			Metrics:  pipeline.NewMetrics(promReg),
			Config:   pipeline.Config{MaxRequestBodyBytes: 1 << 20, MaxUpstreamAttempts: 3, ArchiveBucket: archBucket},
			Logger:   logger,
		}),
		Snapshot: snapStore,
		Registry: promReg,
	})
	gwSrv := httptest.NewServer(gwHandler)
	defer gwSrv.Close()

	// Boot live Kafka Workers for Billing + Usage!
	billConsumer, err := kafka.NewBatchConsumer(brokers, "e2e-bill-"+suffix, kafka.TopicBillingV1)
	if err != nil {
		t.Fatal(err)
	}
	usageConsumer, err := kafka.NewBatchConsumer(brokers, "e2e-usage-"+suffix, kafka.TopicUsageV1)
	if err != nil {
		billConsumer.Close()
		t.Fatal(err)
	}
	workerCtx, workerCancel := context.WithCancel(ctx)
	workerDone := make(chan error, 1)
	go func() {
		workerDone <- worker.RunEngine(workerCtx, worker.Dependencies{
			BillingConsumer: billConsumer,
			BillingSink:     billing.NewWorkerProcessor(txMgr),
			UsageConsumer:   usageConsumer,
			UsageSink:       chClient,
			BatchSize:       100,
			BatchWait:       100 * time.Millisecond,
			Logger:          logger,
		})
	}()
	defer func() {
		workerCancel()
		if wErr := <-workerDone; wErr != nil {
			t.Errorf("workerRun error: %v", wErr)
		}
	}()

	// Execute Gateway Request 1: SSE OpenAI Chat -> failover from 503 Route 1 -> Anthropic Messages Route 2!
	streamReqID := uuid.New()
	req1, _ := http.NewRequest(http.MethodPost, gwSrv.URL+"/v1/chat/completions", strings.NewReader(`{
		"model":"`+dsModelName+`",
		"stream":true,
		"stream_options":{"include_usage":true},
		"messages":[{"role":"user","content":"Say hello E2E"}]
	}`))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("Authorization", "Bearer "+apiKey)
	req1.Header.Set("X-Request-Id", streamReqID.String())
	resp1, err := hc.Do(req1)
	if err != nil {
		t.Fatal(err)
	}
	body1, _ := io.ReadAll(resp1.Body)
	_ = resp1.Body.Close()
	if resp1.StatusCode != http.StatusOK || !strings.Contains(string(body1), "E2E failover 中文") || !strings.Contains(string(body1), "data: [DONE]") {
		t.Fatalf("gateway SSE request failed: (%d) %s", resp1.StatusCode, string(body1))
	}

	// Execute Gateway Request 2: Sync OpenAI Responses -> failover -> Anthropic Messages!
	syncReqID := uuid.New()
	req2, _ := http.NewRequest(http.MethodPost, gwSrv.URL+"/v1/responses", strings.NewReader(`{
		"model":"`+dsModelName+`",
		"stream":false,
		"input":"Sync E2E question"
	}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("x-api-key", apiKey)
	req2.Header.Set("X-Request-Id", syncReqID.String())
	resp2, err := hc.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	body2, _ := io.ReadAll(resp2.Body)
	_ = resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK || !strings.Contains(string(body2), "E2E sync response") {
		t.Fatalf("gateway sync request failed: (%d) %s", resp2.StatusCode, string(body2))
	}

	// Close archiver + flush Kafka producer so segments upload to RustFS immediately and events enter Kafka.
	if err := archiver.Close(ctx); err != nil {
		t.Fatalf("archiver.Close: %v", err)
	}
	if err := producer.Flush(ctx); err != nil {
		t.Fatalf("producer.Flush: %v", err)
	}

	// Cost per request = 1000 * $10/1M + 500 * $20/1M = $0.01 + $0.01 = $0.02 -> 2 requests = $0.04 => PG balance = $49.96!
	expectedBalance := domain.Money(50*domain.MoneyScale - 2*2_000_000)

	// Poll until Worker finishes updating BOTH ClickHouse and PostgreSQL wallet balance.
	deadline := time.Now().Add(20 * time.Second)
	var settledOK, logsOK bool
	for time.Now().Before(deadline) {
		pgWallet, wErr := walletRepo.GetByWorkspaceID(ctx, nil, wsID)
		if wErr == nil && pgWallet.Balance == expectedBalance {
			settledOK = true
		}
		_, chEnv, _ := doEnvelope[ginx.PageResult[struct {
			RequestID     uuid.UUID `json:"request_id"`
			ZDR           bool      `json:"zdr"`
			RetentionTier string    `json:"retention_tier"`
			HasArchive    bool      `json:"has_archive"`
		}]](t, hc, http.MethodGet, adminSrv.URL+"/v1/admin/workspaces/"+wsID.String()+"/request-logs?limit=10", admTok, nil)
		if len(chEnv.Data.Items) == 2 && chEnv.Data.Items[0].HasArchive && chEnv.Data.Items[1].HasArchive {
			logsOK = true
		}
		if settledOK && logsOK {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if !settledOK || !logsOK {
		t.Fatalf("worker did not finish in time: settledOK=%v logsOK=%v", settledOK, logsOK)
	}

	// Admin payload inspection from live RustFS + mandatory view_payload audit log.
	st, payloadEnv, _ := doEnvelope[archive.RequestArchivePayload](
		t, hc, http.MethodGet,
		adminSrv.URL+"/v1/admin/workspaces/"+wsID.String()+"/request-logs/"+streamReqID.String()+"/payload",
		admTok, nil,
	)
	if st != http.StatusOK || payloadEnv.Data.RequestBody == nil ||
		!strings.Contains(*payloadEnv.Data.RequestBody, "Say hello E2E") ||
		payloadEnv.Data.Response.Text != "E2E failover 中文" {
		t.Fatalf("admin ViewPayload mismatch: (%d, %+v)", st, payloadEnv)
	}

	st, auditEnv, _ := doEnvelope[ginx.PageResult[struct {
		Action   string `json:"action"`
		ObjectID string `json:"object_id"`
	}]](t, hc, http.MethodGet, adminSrv.URL+"/v1/admin/audit-logs?workspace_id="+wsID.String()+"&limit=50", admTok, nil)
	if st != 200 {
		t.Fatalf("audit logs = %d", st)
	}
	foundView := false
	for _, a := range auditEnv.Data.Items {
		if a.Action == "view_payload" && a.ObjectID == streamReqID.String() {
			foundView = true
		}
	}
	if !foundView {
		t.Fatalf("missing view_payload audit record for %s", streamReqID)
	}

	// Console log query omits provider_id, provider_model, wallet_id, and archive_key!
	st, conLogsEnv, conRaw := doEnvelope[ginx.PageResult[map[string]any]](
		t, hc, http.MethodGet,
		consoleSrv.URL+"/v1/console/workspaces/"+wsID.String()+"/request-logs?limit=10",
		usrTok, nil,
	)
	if st != 200 || len(conLogsEnv.Data.Items) != 2 {
		t.Fatalf("console request-logs = (%d, %+v)", st, conLogsEnv)
	}
	for _, hidden := range []string{"provider_id", "provider_model", "wallet_id", "archive_key", "claude-e2e"} {
		if strings.Contains(conRaw, hidden) {
			t.Fatalf("console request-logs leaked %q: %s", hidden, conRaw)
		}
	}
	_ = walEnv
}
