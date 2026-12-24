package store

// Recycle bin persistence: snapshots of deleted elements for restore.

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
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
		if errors.Is(mapError(err), core.ErrNotFound) {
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

// archiveDocuments runs on the deletion transaction. A failed snapshot
// rolls back the entire subtree, including entries already staged.
func (r *Documents) archiveDocuments(ctx context.Context, ids []int64, snapshots []core.DocumentSnapshot, userID int64) error {
	if len(ids) != len(snapshots) {
		return core.ErrConflict
	}
	for _, id := range ids {
		if err := r.queries.LockRelationTarget(ctx, core.RelationTargetLockKey("document-editables", id)); err != nil {
			return mapError(err)
		}
	}
	rows, err := r.queries.LockDocumentsForRecycle(ctx, ids)
	if err != nil {
		return mapError(err)
	}
	current := make(map[int64]core.Document, len(rows))
	for _, row := range rows {
		current[row.ID] = mapDocument(row)
	}
	paths := make(map[string]bool, len(ids))
	for i, snap := range snapshots {
		doc, ok := current[snap.ID]
		if !ok || doc.Path != snap.Path || doc.SiteID != snap.SiteID {
			return core.ErrConflict
		}
		snapshots[i].Document = doc
		paths[doc.Path] = true
	}
	content, err := r.WorkingEditableBatch(ctx, ids, func(path string) bool { return paths[path] })
	if err != nil {
		return err
	}
	extras := NewElementExtras(r.queries, r, nil, nil)
	bin := NewRecycleBin(r.queries)
	for _, snap := range snapshots {
		snap.ContentVersion = 1
		snap.Editables = content[snap.ID]
		snap.Properties, err = extras.ListOwnProperties(ctx, core.ElementKindDocument, snap.ID)
		if err != nil {
			return err
		}
		payload, err := json.Marshal(snap)
		if err != nil {
			return err
		}
		_, err = bin.Insert(ctx, core.NewRecycleBinEntry{ElementKind: core.ElementKindDocument, ElementID: snap.ID, Path: snap.Path, KeyName: snap.Key, ElementType: snap.Type, Payload: payload, DeletedBy: userID})
		if err != nil {
			return err
		}
	}
	return nil
}

func insertAsset(ctx context.Context, q *sqlc.Queries, p sqlc.InsertAssetParams) (sqlc.Asset, error) {
	id := core.RestoreBinID(ctx, core.ElementKindAsset, p.Path)
	if id == 0 {
		return q.InsertAsset(ctx, p)
	}
	row, err := q.RestoreAsset(ctx, sqlc.RestoreAssetParams{
		BinID:      id,
		ParentID:   p.ParentID,
		Filename:   p.Filename,
		Path:       p.Path,
		Type:       p.Type,
		MimeType:   p.MimeType,
		SizeBytes:  p.SizeBytes,
		Checksum:   p.Checksum,
		StorageKey: p.StorageKey,
		Width:      p.Width,
		Height:     p.Height,
		Metadata:   p.Metadata,
		CreatedBy:  p.CreatedBy,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, core.ErrConflict
	}
	return row, err
}

func insertObject(ctx context.Context, q *sqlc.Queries, p sqlc.InsertObjectParams) (sqlc.Object, error) {
	id := core.RestoreBinID(ctx, core.ElementKindObject, p.Path)
	if id == 0 {
		return q.InsertObject(ctx, p)
	}
	row, err := q.RestoreObject(ctx, sqlc.RestoreObjectParams{
		BinID:         id,
		ParentID:      p.ParentID,
		Key:           p.Key,
		Path:          p.Path,
		Type:          p.Type,
		ClassID:       p.ClassID,
		Published:     p.Published,
		Data:          p.Data,
		SortIndex:     p.SortIndex,
		CreatedBy:     p.CreatedBy,
		InheritParent: p.InheritParent,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, core.ErrConflict
	}
	return row, err
}

func insertDocument(ctx context.Context, q *sqlc.Queries, p sqlc.InsertDocumentParams) (sqlc.Document, error) {
	id := core.RestoreBinID(ctx, core.ElementKindDocument, p.Path)
	if id == 0 {
		return q.InsertDocument(ctx, p)
	}
	row, err := q.RestoreDocument(ctx, sqlc.RestoreDocumentParams{
		BinID:              id,
		SiteID:             p.SiteID,
		ParentID:           p.ParentID,
		Key:                p.Key,
		Path:               p.Path,
		Type:               p.Type,
		Template:           p.Template,
		Language:           p.Language,
		TranslationGroupID: p.TranslationGroupID,
		SortIndex:          p.SortIndex,
		CreatedBy:          p.CreatedBy,
		SeoTitle:           p.SeoTitle,
		NavName:            p.NavName,
		Controller:         p.Controller,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, core.ErrConflict
	}
	return row, err
}
