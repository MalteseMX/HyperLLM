package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/MalteseMX/HyperLLM/backend/internal/config"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/clickhouse"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/kafka"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/migrator"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/billing"
	"github.com/MalteseMX/HyperLLM/backend/internal/worker"
)

func main() {
	bootLogger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "worker")
	if err := runMain(bootLogger); err != nil {
		bootLogger.Error("service stopped", "error", err)
		os.Exit(1)
	}
}

func runMain(bootLogger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	})).With("service", "worker", "node_id", cfg.NodeID)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	_ = bootLogger

	return runWithConfig(ctx, cfg, logger)
}

func runWithConfig(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}
	if cfg.PostgresDSN == "" {
		return errors.New("HYPERLLM_POSTGRES_DSN is required")
	}

	pool, err := postgres.NewPool(ctx, cfg.PostgresDSN)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	defer pool.Close()

	if cfg.AutoMigrate {
		if err := migrator.MigratePool(ctx, pool, migrator.MigrationUp, logger); err != nil {
			return fmt.Errorf("auto migrate: %w", err)
		}
	}

	chClient, err := clickhouse.NewClient(cfg.ClickHouseURL, cfg.ClickHouseDatabase, cfg.ClickHouseUser, cfg.ClickHousePassword)
	if err != nil {
		return fmt.Errorf("clickhouse: %w", err)
	}
	if err := chClient.Ping(ctx); err != nil {
		return fmt.Errorf("ping clickhouse: %w", err)
	}

	billConsumer, err := kafka.NewBatchConsumer(cfg.KafkaBrokers, "hyperllm-billing-worker", kafka.TopicBillingV1)
	if err != nil {
		return fmt.Errorf("billing kafka consumer: %w", err)
	}
	usageConsumer, err := kafka.NewBatchConsumer(cfg.KafkaBrokers, "hyperllm-usage-worker", kafka.TopicUsageV1)
	if err != nil {
		billConsumer.Close()
		return fmt.Errorf("usage kafka consumer: %w", err)
	}

	txMgr := postgres.NewTxManager(pool)
	billingSink := billing.NewWorkerProcessor(txMgr)

	return worker.RunEngine(ctx, worker.Dependencies{
		BillingConsumer: billConsumer,
		BillingSink:     billingSink,
		UsageConsumer:   usageConsumer,
		UsageSink:       chClient,
		BatchSize:       worker.DefaultBatchSize,
		BatchWait:       worker.DefaultBatchWait,
		Logger:          logger,
	})
}
