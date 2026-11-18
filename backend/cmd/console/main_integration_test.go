//go:build integration

package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/config"
	"github.com/MalteseMX/HyperLLM/backend/internal/crypto"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/ginx"
)

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func TestConsoleCmdStartupLogin428AndShutdown(t *testing.T) {
	dsn := os.Getenv("HYPERLLM_POSTGRES_DSN")
	if dsn == "" {
		t.Fatal("HYPERLLM_POSTGRES_DSN must be set")
	}

	ctx := context.Background()
	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	txMgr := postgres.NewTxManager(pool)
	accountRepo := postgres.NewAccountRepo(txMgr)
	hasher := crypto.NewPasswordHasher()

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	email := "concmd-" + suffix + "@example.com"
	pass := "ConsoleCmd123!"
	pwHash, err := hasher.Hash(pass)
	if err != nil {
		t.Fatal(err)
	}
	var userID uuid.UUID
	if err := txMgr.WithinTx(ctx, func(q *sqlcdb.Queries) error {
		u, createErr := accountRepo.CreateUser(ctx, q, email, nil, pwHash)
		if createErr != nil {
			return createErr
		}
		userID = u.ID
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = pool.Exec(cleanCtx, `DELETE FROM user_session WHERE user_id = $1`, userID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM user_account WHERE id = $1`, userID)
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	baseURL := "http://" + ln.Addr().String()

	cfg := config.Config{
		Env:                  "itconcmd" + suffix,
		NodeID:               "console-it",
		PostgresDSN:          dsn,
		RedisAddr:            envOrDefault("HYPERLLM_REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:        os.Getenv("HYPERLLM_REDIS_PASSWORD"),
		ClickHouseURL:        envOrDefault("HYPERLLM_CLICKHOUSE_URL", "http://127.0.0.1:8123"),
		ClickHouseDatabase:   envOrDefault("HYPERLLM_CLICKHOUSE_DATABASE", "hyperllm"),
		ClickHouseUser:       envOrDefault("HYPERLLM_CLICKHOUSE_USER", "hyperllm"),
		ClickHousePassword:   envOrDefault("HYPERLLM_CLICKHOUSE_PASSWORD", "hyperllm"),
		CredentialKey:        "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		CredentialKeyVersion: "v1",
	}

	srvCtx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- runWithListener(srvCtx, cfg, ln, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	}()

	client := &http.Client{Timeout: 5 * time.Second}
	var token string
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		resp, reqErr := client.Post(baseURL+"/v1/console/auth/login", "application/json", strings.NewReader(`{"email":"`+email+`","password":"`+pass+`"}`))
		if reqErr == nil {
			var env ginx.APIEnvelope[struct {
				AccessToken string `json:"access_token"`
			}]
			_ = json.NewDecoder(resp.Body).Decode(&env)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK && env.Data.AccessToken != "" {
				token = env.Data.AccessToken
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if token == "" {
		cancel()
		t.Fatalf("console server failed to accept login: err=%v", <-errCh)
	}

	req, _ := http.NewRequest(http.MethodGet, baseURL+"/v1/console/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	meResp, err := client.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	_ = meResp.Body.Close()
	if meResp.StatusCode != http.StatusOK {
		cancel()
		t.Fatalf("GET /me = %d, want 200", meResp.StatusCode)
	}

	cancel()
	select {
	case runErr := <-errCh:
		if runErr != nil {
			t.Fatalf("console server shutdown error: %v", runErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("console server did not shut down cleanly")
	}
}
