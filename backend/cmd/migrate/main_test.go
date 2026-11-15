package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
)

func TestRunValidatesArgumentsAndDSN(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	if err := run(context.Background(), []string{"up", "extra"}, logger); err == nil {
		t.Fatal("expected error for extra arguments")
	}
	if err := run(context.Background(), []string{"invalid"}, logger); err == nil {
		t.Fatal("expected error for unsupported command")
	}

	t.Chdir(t.TempDir())
	t.Setenv("HYPERLLM_POSTGRES_DSN", "")
	if err := run(context.Background(), []string{"up"}, logger); err == nil {
		t.Fatal("expected error when HYPERLLM_POSTGRES_DSN is empty")
	}

	t.Setenv("HYPERLLM_POSTGRES_DSN", "postgres://user:pass@localhost:5432/hyperllm?sslmode=disable")
	err := run(context.Background(), []string{"status"}, logger)
	if !errors.Is(err, postgres.ErrMigratorNotConfigured) {
		t.Fatalf("err = %v, want %v", err, postgres.ErrMigratorNotConfigured)
	}
}
