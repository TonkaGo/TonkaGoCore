package store

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// ConflictError reports a unique constraint violation (SQLSTATE 23505), for
// example a duplicate username. It matches core.ErrConflict.
type ConflictError struct {
	Message string
}

func (e *ConflictError) Error() string {
	return "conflict: " + e.Message
}

// Is reports a match with the domain sentinel.
func (e *ConflictError) Is(target error) bool {
	return target == core.ErrConflict
}

// InvalidDataError reports that stored data could not be mapped to a domain
// type.
type InvalidDataError struct {
	Message string
}

func (e *InvalidDataError) Error() string {
	return "invalid data: " + e.Message
}

// mapError translates driver errors into domain errors: unique violations
// become conflicts, missing rows ErrNotFound and unknown languages ErrInvalid.
func mapError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return core.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			// Never surface raw schema/constraint details to editors.
			return &ConflictError{Message: "duplicate entry"}
		case "23503":
			// The caller chose the language and the website. A violation of any
			// other foreign key is a fault of the server.
			if strings.HasSuffix(pgErr.ConstraintName, "language_fkey") {
				return fmt.Errorf("%w: the language is not set up", core.ErrInvalid)
			}
			if pgErr.ConstraintName == "documents_site_id_fkey" {
				return fmt.Errorf("%w: the website does not exist", core.ErrInvalid)
			}
		}
	}
	return fmt.Errorf("sql: %w", err)
}
