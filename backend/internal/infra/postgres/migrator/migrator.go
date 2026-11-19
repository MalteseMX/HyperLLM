// Package migrator runs embedded goose PostgreSQL schema migrations under advisory locks.
package migrator

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/migrations"
)

// MigrationCommand identifies a goose migration CLI operation.
type MigrationCommand string

const (
	MigrationUp     MigrationCommand = "up"
	MigrationStatus MigrationCommand = "status"
	MigrationDown   MigrationCommand = "down"
)

// ParseMigrationCommand validates the requested migration command.
func ParseMigrationCommand(raw string) (MigrationCommand, error) {
	switch MigrationCommand(strings.TrimSpace(raw)) {
	case "", MigrationUp:
		return MigrationUp, nil
	case MigrationStatus:
		return MigrationStatus, nil
	case MigrationDown:
		return MigrationDown, nil
	default:
		return "", fmt.Errorf("unsupported migration command %q: expected up, status, or down", raw)
	}
}

// NewMigrationProvider constructs a goose provider backed by embedded SQL
// migrations and a PostgreSQL session advisory lock.
func NewMigrationProvider(pool *pgxpool.Pool, logger *slog.Logger) (*goose.Provider, error) {
	if pool == nil {
		return nil, errors.New("postgres pool is required")
	}

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return nil, fmt.Errorf("create postgres session locker: %w", err)
	}

	opts := []goose.ProviderOption{
		goose.WithSessionLocker(locker),
	}
	if logger != nil {
		opts = append(opts, goose.WithSlog(logger))
	}

	db := stdlib.OpenDBFromPool(pool)
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, opts...)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create goose provider: %w", err)
	}
	return provider, nil
}

// MigratePool executes the requested goose migration command against an existing pool.
func MigratePool(ctx context.Context, pool *pgxpool.Pool, command MigrationCommand, logger *slog.Logger) error {
	if _, err := ParseMigrationCommand(string(command)); err != nil {
		return err
	}

	provider, err := NewMigrationProvider(pool, logger)
	if err != nil {
		return err
	}
	defer func() {
		_ = provider.Close()
	}()

	switch command {
	case MigrationUp:
		results, err := provider.Up(ctx)
		if err != nil {
			return fmt.Errorf("goose up: %w", err)
		}
		if logger != nil {
			for _, res := range results {
				logger.InfoContext(ctx, "applied migration",
					"version", res.Source.Version,
					"source", res.Source.Path,
					"duration_ms", res.Duration.Milliseconds(),
					"empty", res.Empty,
				)
			}
			if len(results) == 0 {
				logger.InfoContext(ctx, "no pending migrations")
			}
		}
		return nil

	case MigrationStatus:
		statuses, err := provider.Status(ctx)
		if err != nil {
			return fmt.Errorf("goose status: %w", err)
		}
		if logger != nil {
			for _, st := range statuses {
				logger.InfoContext(ctx, "migration status",
					"version", st.Source.Version,
					"source", st.Source.Path,
					"state", string(st.State),
					"applied_at", st.AppliedAt,
				)
			}
		}
		return nil

	case MigrationDown:
		res, err := provider.Down(ctx)
		if err != nil {
			return fmt.Errorf("goose down: %w", err)
		}
		if logger != nil && res != nil {
			logger.InfoContext(ctx, "rolled back migration",
				"version", res.Source.Version,
				"source", res.Source.Path,
				"duration_ms", res.Duration.Milliseconds(),
			)
		}
		return nil
	}

	return fmt.Errorf("unsupported migration command %q", command)
}

// RunMigrations opens a pool from dsn, executes the goose migration command,
// and closes the pool before returning.
func RunMigrations(ctx context.Context, dsn string, command MigrationCommand, logger *slog.Logger) error {
	if _, err := ParseMigrationCommand(string(command)); err != nil {
		return err
	}

	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	return MigratePool(ctx, pool, command, logger)
}
