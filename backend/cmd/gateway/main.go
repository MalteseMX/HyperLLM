package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	goredis "github.com/redis/go-redis/v9"

	"github.com/MalteseMX/HyperLLM/backend/internal/config"
	"github.com/MalteseMX/HyperLLM/backend/internal/crypto"
	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/pipeline"
	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/router"
	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/snapshot"
	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/upstream"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/archive"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/kafka"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/redis"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/billing"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/gatewayhttp"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/httpserver"
)

type redisPinger struct {
	c *goredis.Client
}

func (p redisPinger) Ping(ctx context.Context) error {
	return p.c.Ping(ctx).Err()
}

func main() {
	bootLogger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "gateway")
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
	})).With("service", "gateway", "node_id", cfg.NodeID)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	listener, err := net.Listen("tcp", cfg.GatewayAddress)
	if err != nil {
		_ = bootLogger
		return fmt.Errorf("listen %s: %w", cfg.GatewayAddress, err)
	}
	return runWithListener(ctx, cfg, listener, logger)
}

func runWithListener(ctx context.Context, cfg config.Config, listener net.Listener, logger *slog.Logger) error {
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

	redisClient, err := redis.NewClient(ctx, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		return fmt.Errorf("redis: %w", err)
	}
	defer func() {
		_ = redisClient.Close()
	}()

	kb, err := redis.NewKeyBuilder(cfg.Env)
	if err != nil {
		return fmt.Errorf("redis key builder: %w", err)
	}
	authCache := redis.NewAuthCache(redisClient, kb, redis.DefaultAuthCacheTTL)
	walletStore := redis.NewWalletStore(redisClient, kb)
	pubsub := redis.NewConfigPubSub(redisClient, kb)

	cipher, err := crypto.NewCredentialCipher(cfg.CredentialKeyVersion, cfg.CredentialKey, cfg.CredentialPreviousKeys)
	if err != nil {
		return fmt.Errorf("credential cipher: %w", err)
	}

	txMgr := postgres.NewTxManager(pool)
	gatewayRepo := postgres.NewGatewayRepo(txMgr)
	walletRepo := postgres.NewWalletRepo(txMgr)

	snapStore := snapshot.NewStore(gatewayRepo, cipher, logger)
	if err := snapStore.LoadOnce(ctx); err != nil {
		return fmt.Errorf("load initial gateway snapshot: %w", err)
	}

	bgCtx, bgCancel := context.WithCancel(ctx)
	defer bgCancel()
	go snapStore.Start(bgCtx, pubsub)

	producer, err := kafka.NewProducer(cfg.KafkaBrokers)
	if err != nil {
		return fmt.Errorf("kafka producer: %w", err)
	}

	wal, err := billing.NewBillingWAL(cfg.BillingWALDir, cfg.BillingWALMaxPending, logger)
	if err != nil {
		producer.Close()
		return fmt.Errorf("billing wal: %w", err)
	}
	go wal.StartReplayLoop(bgCtx, 5*time.Second, producer.ProduceBillingSync)

	var archiver *archive.Archiver
	if cfg.ArchiveEnabled {
		s3Store, s3Err := archive.NewS3ObjectStore(ctx, archive.S3Config{
			Endpoint:  cfg.ArchiveEndpoint,
			Region:    cfg.ArchiveRegion,
			AccessKey: cfg.ArchiveAccessKey,
			SecretKey: cfg.ArchiveSecretKey,
		})
		if s3Err != nil {
			producer.Close()
			return fmt.Errorf("archive s3 store: %w", s3Err)
		}
		if ensureErr := s3Store.EnsureBucketAndLifecycle(ctx, cfg.ArchiveBucket); ensureErr != nil {
			producer.Close()
			return fmt.Errorf("archive bucket lifecycle: %w", ensureErr)
		}
		archiver, err = archive.NewArchiver(true, cfg.ArchiveBucket, cfg.NodeID, cfg.ArchiveSpoolDir, s3Store, logger)
		if err != nil {
			producer.Close()
			return fmt.Errorf("archive engine: %w", err)
		}
	}

	promReg := prometheus.NewRegistry()
	promReg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	billingSvc := billing.NewGatewayService(
		walletStore,
		walletRepo,
		producer,
		wal,
		domain.Money(cfg.SystemAdmissionLimitUnit),
		logger,
	)

	pl := pipeline.New(pipeline.Dependencies{
		Snapshot: snapStore,
		Selector: router.NewSelector(nil, nil, nil),
		Auth:     pipeline.NewAuthenticator(authCache, gatewayRepo, logger),
		Billing:  billingSvc,
		Upstream: upstream.NewClient(upstream.Config{
			MaxConnsPerHost: cfg.UpstreamMaxConnsPerHost,
			HeaderTimeout:   cfg.UpstreamHeaderTimeout,
			IdleReadTimeout: cfg.UpstreamIdleReadTimeout,
		}),
		Archiver: archiver,
		Producer: producer,
		Metrics:  pipeline.NewMetrics(promReg),
		Config: pipeline.Config{
			MaxRequestBodyBytes: cfg.MaxRequestBodyBytes,
			MaxUpstreamAttempts: cfg.MaxUpstreamAttempts,
			ArchiveBucket:       cfg.ArchiveBucket,
		},
		Logger: logger,
	})

	handler := gatewayhttp.NewHandler(gatewayhttp.Dependencies{
		Pipeline: pl,
		Snapshot: snapStore,
		Redis:    redisPinger{c: redisClient},
		Registry: promReg,
	})

	logger.Info("gateway server listening", "address", listener.Addr().String(), "archive_enabled", cfg.ArchiveEnabled)
	serveErr := httpserver.Serve(ctx, listener, handler)

	flushCtx, flushCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer flushCancel()
	if archiver != nil {
		if closeErr := archiver.Close(flushCtx); closeErr != nil {
			logger.Error("archive shutdown flush failed", "error", closeErr)
			serveErr = errors.Join(serveErr, closeErr)
		}
	}
	if flushErr := producer.Flush(flushCtx); flushErr != nil {
		logger.Error("kafka flush on shutdown failed", "error", flushErr)
	}
	producer.Close()
	return serveErr
}
