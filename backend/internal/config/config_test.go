package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadFindsNearestEnvironmentFile(t *testing.T) {
	const key = "HYPERLLM_SCAFFOLD_TEST"
	cases := []struct {
		name      string
		directory string
		expected  string
	}{
		{name: "repository root", directory: ".", expected: "root"},
		{name: "backend", directory: "backend", expected: "backend"},
		{name: "nested command", directory: "backend/cmd/gateway", expected: "backend"},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, "backend", "cmd", "gateway"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, ".env"), []byte(key+"=root\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "backend", ".env"), []byte(key+"=backend\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv(key, "")
			if err := os.Unsetenv(key); err != nil {
				t.Fatal(err)
			}
			t.Chdir(filepath.Join(root, filepath.FromSlash(test.directory)))

			cfg, err := Load()
			if err != nil {
				t.Fatal(err)
			}
			if actual := os.Getenv(key); actual != test.expected {
				t.Fatalf("environment value = %q, want %q", actual, test.expected)
			}
			if cfg.Env != "local" ||
				cfg.LogLevel != slog.LevelInfo ||
				cfg.GatewayAddress != ":8080" ||
				cfg.AdminAddress != ":8081" ||
				cfg.ConsoleAddress != ":8082" ||
				cfg.AutoMigrate ||
				!cfg.ArchiveEnabled ||
				cfg.MaxRequestBodyBytes != 2*1024*1024 ||
				cfg.UpstreamHeaderTimeout != 60*time.Second ||
				cfg.UpstreamIdleReadTimeout != 120*time.Second ||
				cfg.BillingWALMaxPending != 10000 {
				t.Fatalf("unexpected default config: %+v", cfg)
			}
		})
	}
}

func TestLoadPreservesProcessEnvironmentAndParsesOverrides(t *testing.T) {
	const key = "HYPERLLM_SCAFFOLD_TEST"
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, ".env"), []byte(key+"=file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(key, "process")
	t.Setenv("HYPERLLM_AUTO_MIGRATE", "true")
	t.Setenv("HYPERLLM_LOG_LEVEL", "debug")
	t.Setenv("HYPERLLM_KAFKA_BROKERS", " kafka-1:9092 , kafka-2:9092 ")
	t.Setenv("HYPERLLM_UPSTREAM_HEADER_TIMEOUT", "45s")
	t.Setenv("HYPERLLM_CLICKHOUSE_URL", "http://127.0.0.1:8123/")
	t.Chdir(directory)

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if actual := os.Getenv(key); actual != "process" {
		t.Fatalf("environment value = %q, want process", actual)
	}
	if !cfg.AutoMigrate || cfg.LogLevel != slog.LevelDebug || cfg.UpstreamHeaderTimeout != 45*time.Second {
		t.Fatalf("unexpected overrides: %+v", cfg)
	}
	if len(cfg.KafkaBrokers) != 2 || cfg.KafkaBrokers[0] != "kafka-1:9092" || cfg.KafkaBrokers[1] != "kafka-2:9092" {
		t.Fatalf("unexpected kafka brokers: %v", cfg.KafkaBrokers)
	}
	if cfg.ClickHouseURL != "http://127.0.0.1:8123" {
		t.Fatalf("unexpected clickhouse url: %q", cfg.ClickHouseURL)
	}
}

func TestLoadValidatesConstraints(t *testing.T) {
	cases := []struct {
		name  string
		env   string
		value string
	}{
		{name: "env colon", env: "HYPERLLM_ENV", value: "bad:env"},
		{name: "log level", env: "HYPERLLM_LOG_LEVEL", value: "trace"},
		{name: "auto migrate", env: "HYPERLLM_AUTO_MIGRATE", value: "not-a-bool"},
		{name: "redis db", env: "HYPERLLM_REDIS_DB", value: "-1"},
		{name: "max body", env: "HYPERLLM_MAX_REQUEST_BODY_BYTES", value: "0"},
		{name: "header timeout", env: "HYPERLLM_UPSTREAM_HEADER_TIMEOUT", value: "-5s"},
		{name: "kafka empty", env: "HYPERLLM_KAFKA_BROKERS", value: " , "},
		{name: "wal max", env: "HYPERLLM_BILLING_WAL_MAX_PENDING", value: "0"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			directory := t.TempDir()
			t.Chdir(directory)
			t.Setenv(tc.env, tc.value)
			if _, err := Load(); err == nil {
				t.Fatalf("expected error for %s=%q", tc.env, tc.value)
			}
		})
	}
}

func TestLoadRejectsMalformedEnvironmentFile(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, ".env"), []byte("INVALID=\"private-environment-value"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(directory)

	_, err := Load()
	if err == nil {
		t.Fatal("expected malformed environment file to fail")
	}
	if strings.Contains(err.Error(), "private-environment-value") {
		t.Fatal("configuration error exposed an environment value")
	}
}
