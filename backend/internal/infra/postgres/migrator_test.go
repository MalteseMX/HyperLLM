package postgres

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
)

func TestParseMigrationCommand(t *testing.T) {
	cases := []struct {
		raw     string
		want    MigrationCommand
		wantErr bool
	}{
		{raw: "", want: MigrationUp},
		{raw: "up", want: MigrationUp},
		{raw: " status ", want: MigrationStatus},
		{raw: "down", want: MigrationDown},
		{raw: "redo", wantErr: true},
	}

	for _, tc := range cases {
		got, err := ParseMigrationCommand(tc.raw)
		if (err != nil) != tc.wantErr {
			t.Fatalf("ParseMigrationCommand(%q) err = %v, wantErr = %v", tc.raw, err, tc.wantErr)
		}
		if got != tc.want {
			t.Fatalf("ParseMigrationCommand(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestNewPoolValidatesDSN(t *testing.T) {
	if _, err := NewPool(context.Background(), "   "); err == nil {
		t.Fatal("expected error for empty DSN")
	}
	if _, err := NewPool(context.Background(), "://bad-dsn"); err == nil || !strings.Contains(err.Error(), "parse postgres dsn") {
		t.Fatalf("unexpected error for invalid DSN: %v", err)
	}
}

func TestMigrationProviderAndRunValidations(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	if _, err := NewMigrationProvider(nil, logger); err == nil {
		t.Fatal("expected error when pool is nil")
	}
	if err := MigratePool(context.Background(), nil, MigrationStatus, logger); err == nil {
		t.Fatal("expected error when pool is nil")
	}
	if err := RunMigrations(context.Background(), "postgres://hyperllm:hyperllm@localhost:5432/hyperllm", MigrationCommand("invalid"), logger); err == nil {
		t.Fatal("expected error for invalid command")
	}
	if err := RunMigrations(context.Background(), "", MigrationUp, logger); err == nil {
		t.Fatal("expected error for empty DSN")
	}
}
