package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"

	"github.com/MalteseMX/HyperLLM/backend/internal/config"
)

func TestRunWithListenerRequiresPostgresDSN(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = ln.Close()
	}()

	err = runWithListener(context.Background(), config.Config{}, ln, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err == nil {
		t.Fatal("expected error when PostgresDSN is empty")
	}
}
