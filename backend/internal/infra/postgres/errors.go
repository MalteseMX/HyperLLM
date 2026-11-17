package postgres

import (
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
)

// MapError translates pgx / PostgreSQL driver errors into domain error sentinels.
func MapError(err error, notFoundMsg, conflictMsg string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		if notFoundMsg == "" {
			notFoundMsg = "resource not found"
		}
		return domain.WrapError(domain.ErrNotFound, notFoundMsg, err)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505": // unique_violation
			if conflictMsg == "" {
				conflictMsg = "resource already exists"
			}
			return domain.WrapError(domain.ErrConflict, conflictMsg, err)
		case "23503": // foreign_key_violation
			if notFoundMsg == "" {
				notFoundMsg = "referenced resource not found"
			}
			return domain.WrapError(domain.ErrNotFound, notFoundMsg, err)
		case "23514", "22P02": // check_violation, invalid_text_representation
			return domain.WrapError(domain.ErrValidation, "invalid field value", err)
		}
	}
	return err
}
