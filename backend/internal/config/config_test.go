package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
			if cfg.Env != "local" || cfg.GatewayAddress != ":8080" || cfg.AdminAddress != ":8081" || cfg.ConsoleAddress != ":8082" || cfg.AutoMigrate {
				t.Fatalf("unexpected default config: %+v", cfg)
			}
		})
	}
}

func TestLoadPreservesProcessEnvironment(t *testing.T) {
	const key = "HYPERLLM_SCAFFOLD_TEST"
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, ".env"), []byte(key+"=file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(key, "process")
	t.Setenv("HYPERLLM_AUTO_MIGRATE", "true")
	t.Chdir(directory)

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if actual := os.Getenv(key); actual != "process" {
		t.Fatalf("environment value = %q, want process", actual)
	}
	if !cfg.AutoMigrate {
		t.Fatal("expected AutoMigrate = true")
	}
}

func TestLoadValidatesEnvAndAutoMigrate(t *testing.T) {
	directory := t.TempDir()
	t.Chdir(directory)

	t.Setenv("HYPERLLM_ENV", "bad:env")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for HYPERLLM_ENV with colon")
	}

	t.Setenv("HYPERLLM_ENV", "prod")
	t.Setenv("HYPERLLM_AUTO_MIGRATE", "not-a-bool")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for invalid HYPERLLM_AUTO_MIGRATE")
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
