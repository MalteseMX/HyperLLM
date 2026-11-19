package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/MalteseMX/HyperLLM/backend/internal/config"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/migrator"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "migrate")
	if err := run(context.Background(), os.Args[1:], logger); err != nil {
		logger.Error("migration failed", "error", err)
		os.Exit(1)
	}
}

func run(parent context.Context, args []string, logger *slog.Logger) error {
	if len(args) > 1 {
		return fmt.Errorf("usage: migrate [up|status|down]")
	}
	rawCommand := "up"
	if len(args) == 1 {
		rawCommand = args[0]
	}

	command, err := migrator.ParseMigrationCommand(rawCommand)
	if err != nil {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info("running postgres goose migration", "command", string(command))
	return migrator.RunMigrations(ctx, cfg.PostgresDSN, command, logger)
}
