package store

// Per-user grid column layouts.

import (
	"context"
	"encoding/json"

	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// UserGridPrefs persists which columns a user shows per grid.
type UserGridPrefs struct {
	queries *sqlc.Queries
}

func NewUserGridPrefs(queries *sqlc.Queries) *UserGridPrefs {
	return &UserGridPrefs{queries: queries}
}

// List returns grid key → ordered column keys of one user.
func (p *UserGridPrefs) List(ctx context.Context, userID int64) (map[string][]string, error) {
	rows, err := p.queries.ListUserGridPrefs(ctx, userID)
	if err != nil {
		return nil, err
	}
	grids := make(map[string][]string, len(rows))
	for _, row := range rows {
		var columns []string
		if err := json.Unmarshal(row.Columns, &columns); err != nil {
			continue
		}
		grids[row.GridKey] = columns
	}
	return grids, nil
}

// Set stores the layout of one grid.
func (p *UserGridPrefs) Set(ctx context.Context, userID int64, gridKey string, columns []string) error {
	raw, err := json.Marshal(columns)
	if err != nil {
		return err
	}
	return p.queries.UpsertUserGridPref(ctx, sqlc.UpsertUserGridPrefParams{UserID: userID, GridKey: gridKey, Columns: raw})
}

// Reset drops the layout of one grid (back to the default).
func (p *UserGridPrefs) Reset(ctx context.Context, userID int64, gridKey string) error {
	return p.queries.DeleteUserGridPref(ctx, sqlc.DeleteUserGridPrefParams{UserID: userID, GridKey: gridKey})
}
