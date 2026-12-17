package store

// Quick search fallback (SQL LIKE) when no search backend is
// configured; the generated queries live in queries/quicksearch.sql.

import (
	"context"

	"github.com/tonkago/tonkago/internal/store/sqlc"
)

// QuickSearchHit is one element match (kind + location).
type QuickSearchHit struct {
	Kind      string `json:"kind"`
	ID        int64  `json:"id"`
	Path      string `json:"path"`
	Title     string `json:"title,omitempty"`
	Published bool   `json:"published"`
}

// SelectorHit carries the subtype and class needed for a filtered picker.
type SelectorHit struct {
	Kind      string `json:"kind"`
	ID        int64  `json:"id"`
	Path      string `json:"path"`
	Title     string `json:"title"`
	Type      string `json:"type"`
	ClassKey  string `json:"class_key,omitempty"`
	ClassName string `json:"class_name,omitempty"`
	Published bool   `json:"published"`
}

// QuickSearch runs the LIKE fallback across the three element trees.
type QuickSearch struct {
	queries *sqlc.Queries
}

func NewQuickSearch(queries *sqlc.Queries) *QuickSearch {
	return &QuickSearch{queries: queries}
}

// SearchSelector applies subtype and class filters before pagination.
func (r *QuickSearch) SearchSelector(ctx context.Context, kind, pattern string, types, classes []string, limit, offset int32) ([]SelectorHit, error) {
	if types == nil {
		types = []string{}
	}
	if classes == nil {
		classes = []string{}
	}
	rows, err := r.queries.SearchSelectorElements(ctx, sqlc.SearchSelectorElementsParams{
		Kind: kind, Pattern: pattern, Types: types, Classes: classes, MaxRows: limit, RowOffset: offset,
	})
	if err != nil {
		return nil, mapError(err)
	}
	hits := make([]SelectorHit, 0, len(rows))
	for _, row := range rows {
		hits = append(hits, SelectorHit{
			Kind: row.Kind, ID: row.ID, Path: row.Path, Title: row.Title, Type: row.Type,
			ClassKey: row.ClassKey, ClassName: row.ClassName, Published: row.Published,
		})
	}
	return hits, nil
}

// CurrentPath reads the stored path of one element, so index hits are
// judged by where the element is now, not where it was indexed.
func (r *QuickSearch) CurrentPath(ctx context.Context, kind string, id int64) (string, bool) {
	switch kind {
	case "document":
		if row, err := r.queries.GetDocumentByID(ctx, id); err == nil {
			return row.Path, true
		}
	case "asset":
		if row, err := r.queries.GetAssetByID(ctx, id); err == nil {
			return row.Path, true
		}
	case "object":
		if row, err := r.queries.GetObjectByID(ctx, id); err == nil {
			return row.Path, true
		}
	}
	return "", false
}

// Search returns up to limit hits per element kind (documents, assets,
// objects); term is already escaped/percent-wrapped by the service.
func (r *QuickSearch) Search(ctx context.Context, pattern string, limit, offset int32) ([]QuickSearchHit, error) {
	documents, err := r.queries.QuickSearchDocuments(ctx, sqlc.QuickSearchDocumentsParams{
		Pattern: pattern, MaxRows: limit, RowOffset: offset,
	})
	if err != nil {
		return nil, mapError(err)
	}
	assets, err := r.queries.QuickSearchAssets(ctx, sqlc.QuickSearchAssetsParams{
		Pattern: pattern, MaxRows: limit, RowOffset: offset,
	})
	if err != nil {
		return nil, mapError(err)
	}
	objects, err := r.queries.QuickSearchObjects(ctx, sqlc.QuickSearchObjectsParams{
		Pattern: pattern, MaxRows: limit, RowOffset: offset,
	})
	if err != nil {
		return nil, mapError(err)
	}
	hits := make([]QuickSearchHit, 0, len(documents)+len(assets)+len(objects))
	for _, row := range documents {
		hits = append(hits, QuickSearchHit{
			Kind: "document", ID: row.ID, Path: row.Path, Title: derefString(row.SeoTitle), Published: row.Published,
		})
	}
	for _, row := range assets {
		hits = append(hits, QuickSearchHit{
			Kind: "asset", ID: row.ID, Path: row.Path, Title: row.Filename,
		})
	}
	for _, row := range objects {
		hits = append(hits, QuickSearchHit{
			Kind: "object", ID: row.ID, Path: row.Path, Title: row.Key, Published: row.Published,
		})
	}
	return hits, nil
}
