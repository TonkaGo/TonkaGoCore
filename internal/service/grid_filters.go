package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

const (
	maxGridFilters     = 50
	maxGridFilterBytes = 8 << 10
	maxGridFilterName  = 80
)

// GridFiltersService keeps the saved filters of one user. A filter only
// holds search criteria: running it goes through the normal listing, so
// it never shows more than its user may see.
type GridFiltersService struct {
	store *store.UserGridFilters
}

func NewGridFiltersService(filters *store.UserGridFilters) *GridFiltersService {
	return &GridFiltersService{store: filters}
}

// List returns the user's filters of all grids.
func (s *GridFiltersService) List(ctx context.Context, userID int64) ([]core.GridFilter, error) {
	return s.store.List(ctx, userID)
}

// Save stores a filter under its name; an existing name is replaced.
func (s *GridFiltersService) Save(ctx context.Context, userID int64, grid, name string, filter json.RawMessage) (core.GridFilter, error) {
	if grid != "object" && grid != "asset" && grid != "document" {
		return core.GridFilter{}, fmt.Errorf("%w: invalid grid key", core.ErrInvalid)
	}
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxGridFilterName || strings.ContainsFunc(name, unicode.IsControl) {
		return core.GridFilter{}, fmt.Errorf("%w: The filter needs a name with at most %d characters", core.ErrInvalid, maxGridFilterName)
	}
	var content map[string]any
	if len(filter) > maxGridFilterBytes || json.Unmarshal(filter, &content) != nil || content == nil || bytes.Contains(filter, []byte(`\u0000`)) {
		return core.GridFilter{}, fmt.Errorf("%w: Invalid filter", core.ErrInvalid)
	}
	others, err := s.store.CountOthers(ctx, userID, grid, name)
	if err != nil {
		return core.GridFilter{}, err
	}
	if others >= maxGridFilters {
		return core.GridFilter{}, fmt.Errorf("%w: At most %d filters can be saved", core.ErrInvalid, maxGridFilters)
	}
	return s.store.Save(ctx, userID, grid, name, filter)
}

// Delete removes one of the user's own filters.
func (s *GridFiltersService) Delete(ctx context.Context, userID, id int64) error {
	deleted, err := s.store.Delete(ctx, userID, id)
	if err != nil {
		return err
	}
	if !deleted {
		return core.ErrNotFound
	}
	return nil
}
