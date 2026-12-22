package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// ObjectQueryFilter selects one page of objects ordered by id; the
// caller enforces the object and class rights.
type ObjectQueryFilter struct {
	IDs         []int64
	ClassID     int64
	Published   *bool
	Data        json.RawMessage
	WithoutData bool
	After       int64
	Limit       int32
}

// ObjectQueryRow is one object of a page.
type ObjectQueryRow struct {
	ID        int64
	ClassID   int64
	Key       string
	Path      string
	Data      json.RawMessage
	Published bool
	// Inherits tells that Data holds only the own values.
	Inherits bool
}

// ObjectQuery reads objects for bundles (bundle.ObjectQueryHost).
type ObjectQuery struct {
	queries *sqlc.Queries
}

func NewObjectQuery(queries *sqlc.Queries) *ObjectQuery {
	return &ObjectQuery{queries: queries}
}

// Page returns at most Limit objects with an id above After.
func (q *ObjectQuery) Page(ctx context.Context, filter ObjectQueryFilter) ([]ObjectQueryRow, error) {
	params := sqlc.ListObjectsByQueryParams{
		After: filter.After, Ids: filter.IDs, Published: filter.Published,
		WithData: !filter.WithoutData, RowLimit: filter.Limit,
	}
	if filter.ClassID > 0 {
		params.ClassID = &filter.ClassID
	}
	if len(filter.Data) > 0 {
		params.DataFilter = filter.Data
	}
	rows, err := q.queries.ListObjectsByQuery(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("query objects: %w", err)
	}
	result := make([]ObjectQueryRow, 0, len(rows))
	for _, row := range rows {
		item := ObjectQueryRow{ID: row.ID, Key: row.Key, Path: row.Path, Data: row.Data, Published: row.Published, Inherits: row.InheritParent}
		if row.ClassID != nil {
			item.ClassID = *row.ClassID
		}
		result = append(result, item)
	}
	return result, nil
}
