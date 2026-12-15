package store

// Recycle bin persistence: snapshots of deleted elements for restore.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store/sqlc"
)

// RecycleBin stores deleted element snapshots.
type RecycleBin struct {
	queries *sqlc.Queries
}

func NewRecycleBin(queries *sqlc.Queries) *RecycleBin {
	return &RecycleBin{queries: queries}
}

// List returns the newest entries with the deleter username.
func (r *RecycleBin) List(ctx context.Context) ([]core.RecycleBinEntry, error) {
	rows, err := r.queries.ListRecycleBin(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	result := make([]core.RecycleBinEntry, 0, len(rows))
	for _, row := range rows {
		result = append(result, core.RecycleBinEntry{
			ID:          row.ID,
			ElementKind: row.ElementKind,
			ElementID:   row.ElementID,
			Path:        row.Path,
			KeyName:     row.KeyName,
			ElementType: row.ElementType,
			DeletedBy:   derefString(row.Username),
			DeletedAt:   row.DeletedAt.Time,
		})
	}
	return result, nil
}

// Get returns one entry (nil when missing).
func (r *RecycleBin) Get(ctx context.Context, id int64) (*core.RecycleBinEntry, error) {
	row, err := r.queries.GetRecycleBinEntry(ctx, id)
	if err != nil {
		if mapError(err) == core.ErrNotFound {
			return nil, nil
		}
		return nil, mapError(err)
	}
	return &core.RecycleBinEntry{
		ID:          row.ID,
		ElementKind: row.ElementKind,
		ElementID:   row.ElementID,
		Path:        row.Path,
		KeyName:     row.KeyName,
		ElementType: row.ElementType,
		DeletedBy:   derefString(row.Username),
		DeletedAt:   row.DeletedAt.Time,
		Payload:     row.Payload,
	}, nil
}

// Insert stores a snapshot before the tree row is removed; deleted_by
// 0 (system deletion) becomes NULL.
func (r *RecycleBin) Insert(ctx context.Context, entry core.NewRecycleBinEntry) (int64, error) {
	var deletedBy *int64
	if entry.DeletedBy > 0 {
		deletedBy = &entry.DeletedBy
	}
	row, err := r.queries.InsertRecycleBinEntry(ctx, sqlc.InsertRecycleBinEntryParams{
		ElementKind: entry.ElementKind,
		ElementID:   entry.ElementID,
		Path:        entry.Path,
		KeyName:     entry.KeyName,
		ElementType: entry.ElementType,
		Payload:     entry.Payload,
		DeletedBy:   deletedBy,
	})
	if err != nil {
		return 0, mapError(err)
	}
	return row, nil
}

// Delete purges one entry; ErrNotFound when missing.
func (r *RecycleBin) Delete(ctx context.Context, id int64) error {
	affected, err := r.queries.DeleteRecycleBinEntry(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// PathOccupied reports whether the path exists in any tree table.
func (r *RecycleBin) PathOccupied(ctx context.Context, kind, path string) (bool, error) {
	switch kind {
	case core.ElementKindDocument:
		rows, err := r.queries.PathOccupiedDocuments(ctx, path)
		return len(rows) > 0, mapError(err)
	case core.ElementKindAsset:
		rows, err := r.queries.PathOccupiedAssets(ctx, path)
		return len(rows) > 0, mapError(err)
	case core.ElementKindObject:
		rows, err := r.queries.PathOccupiedObjects(ctx, path)
		return len(rows) > 0, mapError(err)
	}
	return false, core.ErrInvalid
}

// ListExpired returns entries deleted before cutoff (oldest first).
func (r *RecycleBin) ListExpired(ctx context.Context, cutoff time.Time) ([]core.RecycleBinEntry, error) {
	rows, err := r.queries.ListRecycleBinExpired(ctx, pgtype.Timestamptz{Time: cutoff, Valid: true})
	if err != nil {
		return nil, mapError(err)
	}
	result := make([]core.RecycleBinEntry, 0, len(rows))
	for _, row := range rows {
		result = append(result, core.RecycleBinEntry{
			ID:          row.ID,
			ElementKind: row.ElementKind,
			ElementID:   row.ElementID,
			Path:        row.Path,
			KeyName:     row.KeyName,
			ElementType: row.ElementType,
			DeletedBy:   derefString(row.Username),
			DeletedAt:   row.DeletedAt.Time,
		})
	}
	return result, nil
}
