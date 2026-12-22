package service

// Per-user table layouts: the columns a user shows in a grid, in order.
// Only the user's own rows are reachable; the grid itself decides which
// column keys exist, so unknown keys are simply ignored on the client.

import (
	"context"
	"fmt"
	"regexp"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

var gridKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

const (
	maxGridColumns   = 64
	maxGridColumnKey = 64
)

// GridPrefsService reads and writes the layouts of one user.
type GridPrefsService struct {
	store *store.UserGridPrefs
}

func NewGridPrefsService(prefs *store.UserGridPrefs) *GridPrefsService {
	return &GridPrefsService{store: prefs}
}

// List returns grid key → ordered column keys.
func (s *GridPrefsService) List(ctx context.Context, userID int64) (map[string][]string, error) {
	return s.store.List(ctx, userID)
}

// Set stores the visible columns (in order) of one grid.
func (s *GridPrefsService) Set(ctx context.Context, userID int64, gridKey string, columns []string) ([]string, error) {
	if !gridKeyPattern.MatchString(gridKey) {
		return nil, fmt.Errorf("%w: ungültiger Grid-Schlüssel", core.ErrInvalid)
	}
	clean := make([]string, 0, len(columns))
	seen := map[string]bool{}
	for _, column := range columns {
		if column == "" || len(column) > maxGridColumnKey {
			return nil, fmt.Errorf("%w: ungültiger Spaltenschlüssel", core.ErrInvalid)
		}
		if seen[column] {
			continue
		}
		seen[column] = true
		clean = append(clean, column)
	}
	if len(clean) == 0 || len(clean) > maxGridColumns {
		return nil, fmt.Errorf("%w: mindestens eine und höchstens %d Spalten", core.ErrInvalid, maxGridColumns)
	}
	if err := s.store.Set(ctx, userID, gridKey, clean); err != nil {
		return nil, err
	}
	return clean, nil
}

// Reset returns a grid to its default columns.
func (s *GridPrefsService) Reset(ctx context.Context, userID int64, gridKey string) error {
	if !gridKeyPattern.MatchString(gridKey) {
		return fmt.Errorf("%w: ungültiger Grid-Schlüssel", core.ErrInvalid)
	}
	return s.store.Reset(ctx, userID, gridKey)
}
