// Package config loads process configuration shared by the backend services.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config contains shared process configuration loaded from HYPERLLM_* variables.
type Config struct {
	Env      string
	NodeID   string
	LogLevel slog.Level

	GatewayAddress string
	AdminAddress   string
	ConsoleAddress string

	PostgresDSN string
	AutoMigrate bool

	RedisAddr     string
	RedisPassword string
	RedisDB       int

	KafkaBrokers []string

	ClickHouseURL      string
	ClickHouseDatabase string
	ClickHouseUser     string
	ClickHousePassword string

	ArchiveEnabled   bool
	ArchiveEndpoint  string
	ArchiveRegion    string
	ArchiveBucket    string
	ArchiveAccessKey string
	ArchiveSecretKey string
	ArchiveSpoolDir  string

	CredentialKey          string
	CredentialKeyVersion   string
	CredentialPreviousKeys string
	BootstrapAdminEmail    string
	BootstrapAdminPassword string

	MaxRequestBodyBytes      int64
	UpstreamMaxConnsPerHost  int
	UpstreamHeaderTimeout    time.Duration
	UpstreamIdleReadTimeout  time.Duration
	MaxUpstreamAttempts      int
	SystemAdmissionLimitUnit int64
	BillingWALDir            string
	BillingWALMaxPending     int64
}

// Load reads the nearest .env file without replacing existing environment values.
func Load() (Config, error) {
	if err := loadNearestDotEnv(); err != nil {
		return Config{}, err
	}

	envName := getEnvOrDefault("HYPERLLM_ENV", "local")
	if strings.ContainsAny(envName, ": \t\r\n") {
		return Config{}, fmt.Errorf("invalid HYPERLLM_ENV: must not contain colons or whitespace")
	}

	nodeID := getEnvOrDefault("HYPERLLM_NODE_ID", defaultNodeID())
	logLevel, err := parseLogLevel(getEnvOrDefault("HYPERLLM_LOG_LEVEL", "info"))
	if err != nil {
		return Config{}, err
	}

	autoMigrate, err := getBoolEnvOrDefault("HYPERLLM_AUTO_MIGRATE", false)
	if err != nil {
		return Config{}, err
	}
	redisDB, err := getIntEnvOrDefault("HYPERLLM_REDIS_DB", 0, func(v int) bool { return v >= 0 })
	if err != nil {
		return Config{}, err
	}
	archiveEnabled, err := getBoolEnvOrDefault("HYPERLLM_ARCHIVE_ENABLED", true)
	if err != nil {
		return Config{}, err
	}
	maxRequestBodyBytes, err := getInt64EnvOrDefault("HYPERLLM_MAX_REQUEST_BODY_BYTES", 2*1024*1024, func(v int64) bool { return v > 0 })
	if err != nil {
		return Config{}, err
	}
	upstreamMaxConns, err := getIntEnvOrDefault("HYPERLLM_UPSTREAM_MAX_CONNS_PER_HOST", 4096, func(v int) bool { return v > 0 })
	if err != nil {
		return Config{}, err
	}
	upstreamHeaderTimeout, err := getDurationEnvOrDefault("HYPERLLM_UPSTREAM_HEADER_TIMEOUT", 60*time.Second)
	if err != nil {
		return Config{}, err
	}
	upstreamIdleReadTimeout, err := getDurationEnvOrDefault("HYPERLLM_UPSTREAM_IDLE_READ_TIMEOUT", 120*time.Second)
	if err != nil {
		return Config{}, err
	}
	maxUpstreamAttempts, err := getIntEnvOrDefault("HYPERLLM_MAX_UPSTREAM_ATTEMPTS", 3, func(v int) bool { return v > 0 })
	if err != nil {
		return Config{}, err
	}
	admissionLimit, err := getInt64EnvOrDefault("HYPERLLM_SYSTEM_ADMISSION_LIMIT_UNITS", 0, func(v int64) bool { return v >= 0 })
	if err != nil {
		return Config{}, err
	}
	walMaxPending, err := getInt64EnvOrDefault("HYPERLLM_BILLING_WAL_MAX_PENDING", 10000, func(v int64) bool { return v > 0 })
	if err != nil {
		return Config{}, err
	}

	brokers := splitCSV(getEnvOrDefault("HYPERLLM_KAFKA_BROKERS", "127.0.0.1:9092"))
	if len(brokers) == 0 {
		return Config{}, fmt.Errorf("invalid HYPERLLM_KAFKA_BROKERS: must specify at least one broker")
	}

	return Config{
		Env:      envName,
		NodeID:   nodeID,
		LogLevel: logLevel,

		GatewayAddress: getEnvOrDefault("HYPERLLM_GATEWAY_ADDR", ":8080"),
		AdminAddress:   getEnvOrDefault("HYPERLLM_ADMIN_ADDR", ":8081"),
		ConsoleAddress: getEnvOrDefault("HYPERLLM_CONSOLE_ADDR", ":8082"),

		PostgresDSN: strings.TrimSpace(os.Getenv("HYPERLLM_POSTGRES_DSN")),
		AutoMigrate: autoMigrate,

		RedisAddr:     getEnvOrDefault("HYPERLLM_REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword: os.Getenv("HYPERLLM_REDIS_PASSWORD"),
		RedisDB:       redisDB,

		KafkaBrokers: brokers,

		ClickHouseURL:      strings.TrimRight(getEnvOrDefault("HYPERLLM_CLICKHOUSE_URL", "http://127.0.0.1:8123"), "/"),
		ClickHouseDatabase: getEnvOrDefault("HYPERLLM_CLICKHOUSE_DATABASE", "hyperllm"),
		ClickHouseUser:     getEnvOrDefault("HYPERLLM_CLICKHOUSE_USER", "default"),
		ClickHousePassword: os.Getenv("HYPERLLM_CLICKHOUSE_PASSWORD"),

		ArchiveEnabled:   archiveEnabled,
		ArchiveEndpoint:  strings.TrimRight(getEnvOrDefault("HYPERLLM_ARCHIVE_ENDPOINT", "http://127.0.0.1:9000"), "/"),
		ArchiveRegion:    getEnvOrDefault("HYPERLLM_ARCHIVE_REGION", "us-east-1"),
		ArchiveBucket:    getEnvOrDefault("HYPERLLM_ARCHIVE_BUCKET", "hyperllm-archive"),
		ArchiveAccessKey: strings.TrimSpace(os.Getenv("HYPERLLM_ARCHIVE_ACCESS_KEY")),
		ArchiveSecretKey: strings.TrimSpace(os.Getenv("HYPERLLM_ARCHIVE_SECRET_KEY")),
		ArchiveSpoolDir:  getEnvOrDefault("HYPERLLM_ARCHIVE_SPOOL_DIR", "./data/archive-spool"),

		CredentialKey:          strings.TrimSpace(os.Getenv("HYPERLLM_CREDENTIAL_KEY")),
		CredentialKeyVersion:   getEnvOrDefault("HYPERLLM_CREDENTIAL_KEY_VERSION", "v1"),
		CredentialPreviousKeys: strings.TrimSpace(os.Getenv("HYPERLLM_CREDENTIAL_PREVIOUS_KEYS")),
		BootstrapAdminEmail:    strings.TrimSpace(os.Getenv("HYPERLLM_BOOTSTRAP_ADMIN_EMAIL")),
		BootstrapAdminPassword: os.Getenv("HYPERLLM_BOOTSTRAP_ADMIN_PASSWORD"),

		MaxRequestBodyBytes:      maxRequestBodyBytes,
		UpstreamMaxConnsPerHost:  upstreamMaxConns,
		UpstreamHeaderTimeout:    upstreamHeaderTimeout,
		UpstreamIdleReadTimeout:  upstreamIdleReadTimeout,
		MaxUpstreamAttempts:      maxUpstreamAttempts,
		SystemAdmissionLimitUnit: admissionLimit,
		BillingWALDir:            getEnvOrDefault("HYPERLLM_BILLING_WAL_DIR", "./data/billing-wal"),
		BillingWALMaxPending:     walMaxPending,
	}, nil
}

func loadNearestDotEnv() error {
	directory, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}

	for {
		err = godotenv.Load(filepath.Join(directory, ".env"))
		if err == nil {
			return nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("load environment file %q: invalid or unreadable file", filepath.Join(directory, ".env"))
		}

		parent := filepath.Dir(directory)
		if parent == directory {
			return nil
		}
		directory = parent
	}
}

func defaultNodeID() string {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		return "gateway-1"
	}
	return host
}

func parseLogLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("invalid HYPERLLM_LOG_LEVEL %q: expected debug, info, warn, or error", raw)
	}
}

func getEnvOrDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func getBoolEnvOrDefault(key string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("invalid %s: must be a boolean", key)
	}
	return parsed, nil
}

func getIntEnvOrDefault(key string, fallback int, valid func(int) bool) (int, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil || !valid(parsed) {
		return 0, fmt.Errorf("invalid %s: out of range or not an integer", key)
	}
	return parsed, nil
}

func getInt64EnvOrDefault(key string, fallback int64, valid func(int64) bool) (int64, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || !valid(parsed) {
		return 0, fmt.Errorf("invalid %s: out of range or not an integer", key)
	}
	return parsed, nil
}

func getDurationEnvOrDefault(key string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("invalid %s: must be a positive duration", key)
	}
	return parsed, nil
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
