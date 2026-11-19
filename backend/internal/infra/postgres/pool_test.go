package postgres

import (
	"context"
	"strings"
	"testing"
)

func TestNewPoolValidatesDSN(t *testing.T) {
	if _, err := NewPool(context.Background(), "   "); err == nil {
		t.Fatal("expected error for empty DSN")
	}
	if _, err := NewPool(context.Background(), "://bad-dsn"); err == nil || !strings.Contains(err.Error(), "parse postgres dsn") {
		t.Fatalf("unexpected error for invalid DSN: %v", err)
	}
}
