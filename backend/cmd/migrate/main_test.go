package main

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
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
	err := run(context.Background(), []string{"up"}, logger)
	if err == nil || !strings.Contains(err.Error(), "HYPERLLM_POSTGRES_DSN") {
		t.Fatalf("err = %v, want missing HYPERLLM_POSTGRES_DSN error", err)
	}

	t.Setenv("HYPERLLM_POSTGRES_DSN", "://invalid-dsn")
	err = run(context.Background(), []string{"status"}, logger)
	if err == nil || !strings.Contains(err.Error(), "parse postgres dsn") {
		t.Fatalf("err = %v, want parse postgres dsn error", err)
	}
}
