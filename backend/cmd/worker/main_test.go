package main

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/MalteseMX/HyperLLM/backend/internal/config"
)

func TestRunWithConfigRequiresPostgresDSN(t *testing.T) {
	err := runWithConfig(context.Background(), config.Config{}, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err == nil {
		t.Fatal("expected error when PostgresDSN is empty")
	}
}
