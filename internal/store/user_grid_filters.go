package store

// Saved grid filters per user.

import (
	"context"
	"encoding/json"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// UserGridFilters persists the saved filters of the grids.
type UserGridFilters struct {
	queries *sqlc.Queries
}

func NewUserGridFilters(queries *sqlc.Queries) *UserGridFilters {
	return &UserGridFilters{queries: queries}
}

// List returns all saved filters of one user.
func (f *UserGridFilters) List(ctx context.Context, userID int64) ([]core.GridFilter, error) {
	rows, err := f.queries.ListUserGridFilters(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	filters := make([]core.GridFilter, 0, len(rows))
	for _, row := range rows {
		filters = append(filters, core.GridFilter{ID: row.ID, Grid: row.Grid, Name: row.Name, Filter: row.Filter})
	}
	return filters, nil
}

// CountOthers counts the filters of a grid that have another name.
func (f *UserGridFilters) CountOthers(ctx context.Context, userID int64, grid, name string) (int64, error) {
	count, err := f.queries.CountOtherUserGridFilters(ctx, sqlc.CountOtherUserGridFiltersParams{UserID: userID, Grid: grid, Name: name})
	return count, mapError(err)
}

// Save stores a filter; the same name replaces the previous one.
func (f *UserGridFilters) Save(ctx context.Context, userID int64, grid, name string, filter json.RawMessage) (core.GridFilter, error) {
	row, err := f.queries.UpsertUserGridFilter(ctx, sqlc.UpsertUserGridFilterParams{UserID: userID, Grid: grid, Name: name, Filter: filter})
	if err != nil {
		return core.GridFilter{}, mapError(err)
	}
	return core.GridFilter{ID: row.ID, Grid: row.Grid, Name: row.Name, Filter: row.Filter}, nil
}

// Delete removes one filter of the user (false: not theirs or gone).
func (f *UserGridFilters) Delete(ctx context.Context, userID, id int64) (bool, error) {
	affected, err := f.queries.DeleteUserGridFilter(ctx, sqlc.DeleteUserGridFilterParams{UserID: userID, ID: id})
	return affected > 0, mapError(err)
}
