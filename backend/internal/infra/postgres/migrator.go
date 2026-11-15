package postgres

import (
	"context"
	"errors"
	"fmt"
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
	switch MigrationCommand(raw) {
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

// ErrMigratorNotConfigured is returned until the goose + pgx/v5 provider is wired
// with baseline SQL migrations under backend/migrations.
var ErrMigratorNotConfigured = errors.New("postgres goose migrator is not wired yet")

// RunMigrations validates inputs and dispatches goose schema migrations.
func RunMigrations(ctx context.Context, dsn string, command MigrationCommand) error {
	if dsn == "" {
		return errors.New("HYPERLLM_POSTGRES_DSN is required for database migrations")
	}
	if _, err := ParseMigrationCommand(string(command)); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return ErrMigratorNotConfigured
}
