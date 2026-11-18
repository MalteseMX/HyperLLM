//go:build integration

package main

import (
	"bytes"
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
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/ginx"
)

func doAdminJSON[T any](t *testing.T, client *http.Client, method, url, bearer string, body any) (int, ginx.APIEnvelope[T]) {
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
		t.Fatal(err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	var env ginx.APIEnvelope[T]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, env
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func TestAdminCmdBootstrapDegradedCipherTOTP428AndShutdown(t *testing.T) {
	dsn := os.Getenv("HYPERLLM_POSTGRES_DSN")
	if dsn == "" {
		t.Fatal("HYPERLLM_POSTGRES_DSN must be set")
	}

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	bootEmail := "boot-" + suffix + "@example.com"
	bootPass := "BootAdmin123!"

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		pool, err := postgres.NewPool(cleanCtx, dsn)
		if err != nil {
			return
		}
		defer pool.Close()
		_, _ = pool.Exec(cleanCtx, `DELETE FROM audit_log WHERE actor_admin_id IN (SELECT id FROM admin_account WHERE email = $1)`, bootEmail)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM admin_session WHERE admin_id IN (SELECT id FROM admin_account WHERE email = $1)`, bootEmail)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM admin_account WHERE email = $1`, bootEmail)
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	baseURL := "http://" + ln.Addr().String()

	cfg := config.Config{
		Env:                    "itcmd" + suffix,
		NodeID:                 "admin-it",
		PostgresDSN:            dsn,
		AutoMigrate:            true,
		RedisAddr:              envOrDefault("HYPERLLM_REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:          os.Getenv("HYPERLLM_REDIS_PASSWORD"),
		ClickHouseURL:          envOrDefault("HYPERLLM_CLICKHOUSE_URL", "http://127.0.0.1:8123"),
		ClickHouseDatabase:     envOrDefault("HYPERLLM_CLICKHOUSE_DATABASE", "hyperllm"),
		ClickHouseUser:         envOrDefault("HYPERLLM_CLICKHOUSE_USER", "hyperllm"),
		ClickHousePassword:     envOrDefault("HYPERLLM_CLICKHOUSE_PASSWORD", "hyperllm"),
		ArchiveEnabled:         true,
		ArchiveEndpoint:        envOrDefault("HYPERLLM_ARCHIVE_ENDPOINT", "http://127.0.0.1:9000"),
		ArchiveRegion:          envOrDefault("HYPERLLM_ARCHIVE_REGION", "us-east-1"),
		ArchiveBucket:          envOrDefault("HYPERLLM_ARCHIVE_BUCKET", "hyperllm-archive"),
		ArchiveAccessKey:       envOrDefault("HYPERLLM_ARCHIVE_ACCESS_KEY", "hyperllm"),
		ArchiveSecretKey:       envOrDefault("HYPERLLM_ARCHIVE_SECRET_KEY", "hyperllm-secret"),
		CredentialKey:          "", // Intentionally unconfigured to verify degraded startup + 503 on TOTP setup
		CredentialKeyVersion:   "v1",
		BootstrapAdminEmail:    bootEmail,
		BootstrapAdminPassword: bootPass,
	}

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- runWithListener(ctx, cfg, ln, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	}()

	client := &http.Client{Timeout: 5 * time.Second}
	var token string
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		resp, reqErr := client.Post(baseURL+"/v1/admin/auth/login", "application/json", strings.NewReader(`{"email":"`+bootEmail+`","password":"`+bootPass+`"}`))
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
		t.Fatalf("admin server failed to serve bootstrapped login: err=%v", <-errCh)
	}

	// Unconfigured CredentialKey must degrade credential/TOTP ops to 503 rather than blocking startup.
	st, env503 := doAdminJSON[any](t, client, http.MethodPost, baseURL+"/v1/admin/auth/totp/setup", token, nil)
	if st != http.StatusServiceUnavailable || env503.Code != "service_unavailable" {
		t.Fatalf("degraded totp setup = (%d, %+v), want 503", st, env503)
	}

	// Graceful shutdown verification.
	cancel()
	select {
	case runErr := <-errCh:
		if runErr != nil {
			t.Fatalf("runWithListener returned error on shutdown: %v", runErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("admin server did not shut down cleanly")
	}

	// Also validate 428 second-factor workflow when CredentialKey IS configured.
	ln2, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg.CredentialKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=" // 32 zero bytes base64
	ctx2, cancel2 := context.WithCancel(context.Background())
	errCh2 := make(chan error, 1)
	go func() {
		errCh2 <- runWithListener(ctx2, cfg, ln2, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	}()
	baseURL2 := "http://" + ln2.Addr().String()
	deadline2 := time.Now().Add(10 * time.Second)
	token2 := ""
	for time.Now().Before(deadline2) {
		resp, reqErr := client.Post(baseURL2+"/v1/admin/auth/login", "application/json", strings.NewReader(`{"email":"`+bootEmail+`","password":"`+bootPass+`"}`))
		if reqErr == nil {
			var env ginx.APIEnvelope[struct {
				AccessToken string `json:"access_token"`
			}]
			_ = json.NewDecoder(resp.Body).Decode(&env)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				token2 = env.Data.AccessToken
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if token2 == "" {
		cancel2()
		t.Fatal("second server failed to start")
	}

	st, setupEnv := doAdminJSON[struct {
		Secret string `json:"secret"`
	}](t, client, http.MethodPost, baseURL2+"/v1/admin/auth/totp/setup", token2, nil)
	if st != http.StatusOK || setupEnv.Data.Secret == "" {
		t.Fatalf("totp setup = (%d, %+v)", st, setupEnv)
	}
	code, err := crypto.GenerateTOTPCode(setupEnv.Data.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	st, confEnv := doAdminJSON[struct {
		Codes []string `json:"codes"`
	}](t, client, http.MethodPost, baseURL2+"/v1/admin/auth/totp/confirm", token2, map[string]string{"code": code})
	if st != http.StatusOK || len(confEnv.Data.Codes) != 10 {
		t.Fatalf("totp confirm = (%d, %+v)", st, confEnv)
	}

	// Next login without TOTP code must return HTTP 428 second_factor_required.
	st, env428 := doAdminJSON[any](t, client, http.MethodPost, baseURL2+"/v1/admin/auth/login", "", map[string]string{
		"email":    bootEmail,
		"password": bootPass,
	})
	if st != http.StatusPreconditionRequired || env428.Code != "second_factor_required" {
		t.Fatalf("login without 2FA = (%d, %+v), want 428 second_factor_required", st, env428)
	}

	// Login with one-time recovery code succeeds (and consumes it).
	st, login2FA := doAdminJSON[struct {
		AccessToken string `json:"access_token"`
	}](t, client, http.MethodPost, baseURL2+"/v1/admin/auth/login", "", map[string]string{
		"email":         bootEmail,
		"password":      bootPass,
		"recovery_code": confEnv.Data.Codes[0],
	})
	if st != http.StatusOK || login2FA.Data.AccessToken == "" {
		t.Fatalf("login with recovery code = (%d, %+v)", st, login2FA)
	}

	// Last super_admin cannot demote self -> 422!
	st, meEnv := doAdminJSON[struct {
		ID string `json:"id"`
	}](t, client, http.MethodGet, baseURL2+"/v1/admin/admins/me", login2FA.Data.AccessToken, nil)
	if st != http.StatusOK {
		t.Fatalf("GET /admins/me = %d", st)
	}
	st, lastSuper := doAdminJSON[any](t, client, http.MethodPatch, baseURL2+"/v1/admin/admins/"+meEnv.Data.ID, login2FA.Data.AccessToken, map[string]string{
		"role": "admin",
	})
	if st != http.StatusUnprocessableEntity || lastSuper.Code != "unprocessable_entity" {
		t.Fatalf("demote last super_admin = (%d, %+v), want 422", st, lastSuper)
	}

	cancel2()
	if err := <-errCh2; err != nil {
		t.Fatalf("second shutdown err: %v", err)
	}
}
