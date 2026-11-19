//go:build integration

package migrator

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"
)

func TestMigrationsUpAndStatusIntegration(t *testing.T) {
	dsn := os.Getenv("HYPERLLM_POSTGRES_DSN")
	if dsn == "" {
		t.Fatal("HYPERLLM_POSTGRES_DSN must be set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := RunMigrations(ctx, dsn, MigrationUp, logger); err != nil {
		t.Fatalf("RunMigrations up: %v", err)
	}
	if err := RunMigrations(ctx, dsn, MigrationStatus, logger); err != nil {
		t.Fatalf("RunMigrations status: %v", err)
	}
}
