package store

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrNotFound reports that the requested row does not exist.
var ErrNotFound = errors.New("not found")

// ConflictError reports a unique constraint violation (SQLSTATE 23505), for
// example a duplicate username.
type ConflictError struct {
	Message string
}

func (e *ConflictError) Error() string {
	return "conflict: " + e.Message
}

// InvalidDataError reports that stored data could not be mapped to a domain
// type.
type InvalidDataError struct {
	Message string
}

func (e *InvalidDataError) Error() string {
	return "invalid data: " + e.Message
}

// mapError translates driver errors into the store error type, mirroring
// Rust's map_sqlx_error.
func mapError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return &ConflictError{Message: pgErr.Message}
		}
	}
	return fmt.Errorf("sql: %w", err)
}
