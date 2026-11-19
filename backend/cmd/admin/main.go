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

	"github.com/gin-gonic/gin"

	"github.com/MalteseMX/HyperLLM/backend/internal/config"
	"github.com/MalteseMX/HyperLLM/backend/internal/crypto"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/archive"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/clickhouse"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/migrator"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/redis"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/audit"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/auth"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/billing"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/catalog"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/payload"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/requestlog"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/tenant"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/adminhttp"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/httpserver"
)

func main() {
	bootLogger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "admin")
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
	})).With("service", "admin", "node_id", cfg.NodeID)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	listener, err := net.Listen("tcp", cfg.AdminAddress)
	if err != nil {
		_ = bootLogger
		return fmt.Errorf("listen %s: %w", cfg.AdminAddress, err)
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

	if cfg.AutoMigrate {
		if err := migrator.MigratePool(ctx, pool, migrator.MigrationUp, logger); err != nil {
			return fmt.Errorf("auto migrate: %w", err)
		}
	}

	redisClient, err := redis.NewClient(ctx, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		return fmt.Errorf("redis: %w", err)
	}
	defer func() {
		_ = redisClient.Close()
	}()

	keyBuilder, err := redis.NewKeyBuilder(cfg.Env)
	if err != nil {
		return fmt.Errorf("redis key builder: %w", err)
	}
	authCache := redis.NewAuthCache(redisClient, keyBuilder, redis.DefaultAuthCacheTTL)
	walletStore := redis.NewWalletStore(redisClient, keyBuilder)
	pubsub := redis.NewConfigPubSub(redisClient, keyBuilder)

	cipher, err := crypto.NewCredentialCipher(cfg.CredentialKeyVersion, cfg.CredentialKey, cfg.CredentialPreviousKeys)
	if err != nil {
		return fmt.Errorf("credential cipher: %w", err)
	}
	hasher := crypto.NewPasswordHasher()

	txMgr := postgres.NewTxManager(pool)
	accountRepo := postgres.NewAccountRepo(txMgr)
	tenantRepo := postgres.NewTenantRepo(txMgr)
	catalogRepo := postgres.NewCatalogRepo(txMgr)
	walletRepo := postgres.NewWalletRepo(txMgr)
	auditRec := audit.NewRecorder(postgres.NewAuditRepo(txMgr))

	if err := auth.BootstrapSuperAdmin(ctx, txMgr, accountRepo, hasher, cfg.BootstrapAdminEmail, cfg.BootstrapAdminPassword); err != nil {
		return fmt.Errorf("bootstrap super_admin: %w", err)
	}

	chClient, err := clickhouse.NewClient(cfg.ClickHouseURL, cfg.ClickHouseDatabase, cfg.ClickHouseUser, cfg.ClickHousePassword)
	if err != nil {
		return fmt.Errorf("clickhouse: %w", err)
	}

	var archReader *archive.Reader
	if cfg.ArchiveEnabled {
		s3Store, s3Err := archive.NewS3ObjectStore(ctx, archive.S3Config{
			Endpoint:  cfg.ArchiveEndpoint,
			Region:    cfg.ArchiveRegion,
			AccessKey: cfg.ArchiveAccessKey,
			SecretKey: cfg.ArchiveSecretKey,
		})
		if s3Err != nil {
			return fmt.Errorf("archive s3 store: %w", s3Err)
		}
		archReader, err = archive.NewReader(s3Store)
		if err != nil {
			return fmt.Errorf("archive reader: %w", err)
		}
	}

	authSvc := auth.NewService(auth.NewAdminPrincipalStore(txMgr, accountRepo), hasher, cipher, auth.Config{})
	tenantSvc := tenant.NewService(txMgr, accountRepo, tenantRepo, auditRec, hasher, authCache, logger)
	catalogSvc := catalog.NewService(txMgr, catalogRepo, auditRec, cipher, pubsub, logger)
	walletSvc := billing.NewWalletService(txMgr, walletRepo, tenantRepo, auditRec, walletStore, authCache, logger)
	logSvc := requestlog.NewService(tenantRepo, chClient)
	payloadSvc := payload.NewService(tenantRepo, chClient, archReader, auditRec)

	gin.SetMode(gin.ReleaseMode)
	handler := adminhttp.NewHandler(logger, adminhttp.Dependencies{
		Accounts: accountRepo,
		Auth:     authSvc,
		Tenants:  tenantSvc,
		Catalog:  catalogSvc,
		Wallets:  walletSvc,
		Logs:     logSvc,
		Payloads: payloadSvc,
		Audit:    auditRec,
	})

	logger.Info("http server listening", "address", listener.Addr().String(), "archive_enabled", cfg.ArchiveEnabled)
	return httpserver.Serve(ctx, listener, handler)
}
