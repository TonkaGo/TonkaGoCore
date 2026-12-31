package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// Assets provides asset tree persistence.
type Assets struct {
	queries *sqlc.Queries
	pool    *pgxpool.Pool
}

func NewAssets(pool *pgxpool.Pool, queries *sqlc.Queries) *Assets {
	return &Assets{queries: queries, pool: pool}
}

// Create inserts an asset row.
func (r *Assets) Create(ctx context.Context, asset core.NewAsset) (core.Asset, error) {
	row, err := insertAsset(ctx, r.queries, sqlc.InsertAssetParams{
		ParentID:   asset.ParentID,
		Filename:   asset.Filename,
		Path:       asset.Path,
		Type:       asset.Type,
		MimeType:   &asset.MimeType,
		SizeBytes:  &asset.SizeBytes,
		Checksum:   &asset.Checksum,
		StorageKey: &asset.StorageKey,
		Width:      asset.Width,
		Height:     asset.Height,
		Metadata:   asset.Metadata,
		CreatedBy:  asset.CreatedBy,
	})
	if err != nil {
		return core.Asset{}, mapError(err)
	}
	return mapAsset(row), nil
}

// CreateFolder inserts a folder node without file data.
func (r *Assets) CreateFolder(ctx context.Context, asset core.NewAsset) (core.Asset, error) {
	mimeType := ""
	sizeBytes := int64(0)
	checksum := ""
	storageKey := ""
	row, err := insertAsset(ctx, r.queries, sqlc.InsertAssetParams{
		ParentID:   asset.ParentID,
		Filename:   asset.Filename,
		Path:       asset.Path,
		Type:       asset.Type,
		MimeType:   &mimeType,
		SizeBytes:  &sizeBytes,
		Checksum:   &checksum,
		StorageKey: &storageKey,
		Width:      nil,
		Height:     nil,
		Metadata:   []byte("{}"),
		CreatedBy:  asset.CreatedBy,
	})
	if err != nil {
		return core.Asset{}, mapError(err)
	}
	return mapAsset(row), nil
}

// Get returns nil when the asset does not exist.
func (r *Assets) Get(ctx context.Context, id int64) (*core.Asset, error) {
	PageDependsOn(ctx, "assets", id)
	row, err := r.queries.GetAssetByID(ctx, id)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapAsset(row)
	return &mapped, nil
}

// GetByPath returns nil when no asset sits at that path.
func (r *Assets) GetByPath(ctx context.Context, path string) (*core.Asset, error) {
	PageDependsOn(ctx, "assets")
	row, err := r.queries.GetAssetByPath(ctx, path)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapAsset(row)
	return &mapped, nil
}

// ListChildren returns the children of a node (folders first).
func (r *Assets) ListChildren(ctx context.Context, parentID int64) ([]core.Asset, error) {
	PageDependsOn(ctx, "assets")
	rows, err := r.queries.ListAssetChildren(ctx, &parentID)
	if err != nil {
		return nil, mapError(err)
	}
	assets := make([]core.Asset, len(rows))
	for i := range rows {
		assets[i] = mapAsset(rows[i].Asset)
		assets[i].ChildCount = int(rows[i].ChildCount)
	}
	return assets, nil
}

// ListRoots returns the root nodes with their child counts.
func (r *Assets) ListRoots(ctx context.Context) ([]core.Asset, error) {
	rows, err := r.queries.ListRootAssets(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	assets := make([]core.Asset, len(rows))
	for i := range rows {
		assets[i] = mapAsset(rows[i].Asset)
		assets[i].ChildCount = int(rows[i].ChildCount)
	}
	return assets, nil
}

// ReferencedStorageKeys lists every storage key still referenced
// by assets, their versions, video renditions and posters (the
// complement on disk is orphaned — see the cleanup-orphans command).
func (r *Assets) ReferencedStorageKeys(ctx context.Context) ([]string, error) {
	rows, err := r.queries.ListReferencedStorageKeys(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	keys := make([]string, 0, len(rows))
	for _, row := range rows {
		if row != nil && *row != "" {
			keys = append(keys, *row)
		}
	}
	return keys, nil
}

// AllAssetIDs lists the ids of all asset rows (roots and children).
func (r *Assets) AllAssetIDs(ctx context.Context) ([]int64, error) {
	ids, err := r.queries.ListAssetIDs(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	return ids, nil
}

// AssetIDsByType selects candidates for background media jobs.
func (r *Assets) AssetIDsByType(ctx context.Context, kind string) ([]int64, error) {
	ids, err := r.queries.ListAssetIDsByType(ctx, kind)
	if err != nil {
		return nil, mapError(err)
	}
	return ids, nil
}

// CountChildren reports how many children an asset has.
func (r *Assets) CountChildren(ctx context.Context, id int64) (int, error) {
	count, err := r.queries.CountAssetChildren(ctx, &id)
	if err != nil {
		return 0, mapError(err)
	}
	return int(count), nil
}

// UpdateMetadata replaces the metadata JSONB.
func (r *Assets) UpdateMetadata(ctx context.Context, id int64, metadata json.RawMessage) (core.Asset, error) {
	row, err := r.queries.UpdateAssetMetadata(ctx, sqlc.UpdateAssetMetadataParams{
		ID:       id,
		Metadata: metadata,
	})
	if err != nil {
		return core.Asset{}, mapError(err)
	}
	return mapAsset(row), nil
}

// UpdateFile replaces the file data of an asset (new version).
func (r *Assets) UpdateFile(ctx context.Context, id int64, checksum, storageKey string, sizeBytes int64, width, height *int32) (core.Asset, error) {
	row, err := r.queries.UpdateAssetFile(ctx, sqlc.UpdateAssetFileParams{
		ID:         id,
		Checksum:   &checksum,
		StorageKey: &storageKey,
		SizeBytes:  &sizeBytes,
		Width:      width,
		Height:     height,
	})
	if err != nil {
		return core.Asset{}, mapError(err)
	}
	return mapAsset(row), nil
}

// Delete removes an asset row; ErrNotFound when it does not exist.
func (r *Assets) Delete(ctx context.Context, id int64) error {
	affected, err := r.queries.DeleteAsset(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// DeleteSubtree removes assets in one statement. Asset versions
// cascade; referenced documents and objects stay untouched.
func (r *Assets) DeleteSubtree(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	if _, err := r.queries.DeleteAssetsByIDs(ctx, ids); err != nil {
		return mapError(err)
	}
	return nil
}

// Rename changes the filename and path of an asset; for a folder the
// descendants' paths follow in the same transaction (old path grants
// must not keep applying).
func (r *Assets) Rename(ctx context.Context, id int64, filename, path, oldPath string) (core.Asset, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return core.Asset{}, mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	if _, err := tx.Exec(ctx, "SELECT 1 FROM assets WHERE id = $1 FOR UPDATE", id); err != nil {
		return core.Asset{}, mapError(err)
	}
	current, err := queries.GetAssetByID(ctx, id)
	if err != nil {
		return core.Asset{}, mapError(err)
	}
	// Under the row lock, confirm the path is still the one the service
	// authorised: a concurrent move in between would otherwise re-path
	// the asset from a stale state, leaving it under the old path rights
	// while parent_id points to the move target.
	if current.Path != oldPath {
		return core.Asset{}, fmt.Errorf("%w: The element has been moved in the meantime, please try again", core.ErrConflict)
	}
	row, err := queries.RenameAsset(ctx, sqlc.RenameAssetParams{
		ID:       id,
		Filename: filename,
		Path:     path,
	})
	if err != nil {
		return core.Asset{}, mapError(err)
	}
	if current.Path != row.Path && current.Path != "/" {
		if _, err := queries.MoveAssetSubtree(ctx, sqlc.MoveAssetSubtreeParams{
			ID: id, OldPath: current.Path, OldPattern: likeEscape(current.Path), NewPath: row.Path,
		}); err != nil {
			return core.Asset{}, mapError(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return core.Asset{}, mapError(err)
	}
	return mapAsset(row), nil
}

// Reorder writes the sibling order in one transaction: ids in their
// new order become sort_index 0..n; every id must stay a child of
// parentID (nil = root level).
func (r *Assets) Reorder(ctx context.Context, parentID *int64, ids []int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	for index, id := range ids {
		affected, err := queries.ReorderAsset(ctx, sqlc.ReorderAssetParams{
			ID:        id,
			SortIndex: int32(index),
			ParentID:  parentID,
		})
		if err != nil {
			return mapError(err)
		}
		if affected == 0 {
			return fmt.Errorf("%w: Asset %d does not belong under this parent", core.ErrConflict, id)
		}
	}
	return tx.Commit(ctx)
}

// SetLocked toggles the write protection of an asset.
func (r *Assets) SetLocked(ctx context.Context, id int64, locked bool) (core.Asset, error) {
	row, err := r.queries.SetAssetLocked(ctx, sqlc.SetAssetLockedParams{
		ID:     id,
		Locked: locked,
	})
	if err != nil {
		return core.Asset{}, mapError(err)
	}
	return mapAsset(row), nil
}

// MoveAsset moves an asset below a new parent and updates the subtree
// paths in the same transaction.
func (r *Assets) MoveAsset(ctx context.Context, id int64, parentID *int64, newPath, oldPath string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	if err := lockMove(ctx, tx, "assets", id, parentID, newPath, oldPath); err != nil {
		return err
	}

	if _, err := queries.MoveAsset(ctx, sqlc.MoveAssetParams{
		ID:       id,
		ParentID: parentID,
		NewPath:  newPath,
	}); err != nil {
		return mapError(err)
	}
	if _, err := queries.MoveAssetSubtree(ctx, sqlc.MoveAssetSubtreeParams{
		ID:         id,
		OldPath:    oldPath,
		OldPattern: likeEscape(oldPath),
		NewPath:    newPath,
	}); err != nil {
		return mapError(err)
	}
	return tx.Commit(ctx)
}

// Search returns assets whose filename or path contains the term,
// one page at a time.
func (r *Assets) Search(ctx context.Context, term string, limit, offset int32) ([]core.Asset, error) {
	rows, err := r.queries.SearchAssets(ctx, sqlc.SearchAssetsParams{
		Pattern: "%" + likeEscape(term) + "%", MaxRows: limit, RowOffset: offset,
	})
	if err != nil {
		return nil, mapError(err)
	}
	return mapAssets(rows), nil
}

// HasPublicReference reports whether a published document references
// the asset (relations mirror or published asset link).
func (r *Assets) HasPublicReference(ctx context.Context, id int64) (bool, error) {
	PageDependsOn(ctx, "references")
	PageDependsOn(ctx, "documents")
	PageDependsOn(ctx, "assets", id)
	public, err := r.queries.AssetHasPublicReference(ctx, id)
	if err != nil {
		return false, mapError(err)
	}
	return public, nil
}

// OriginalLinked reports whether a published document links the file
// itself instead of only showing it.
func (r *Assets) OriginalLinked(ctx context.Context, id int64) (bool, error) {
	linked, err := r.queries.AssetOriginalLinked(ctx, id)
	if err != nil {
		return false, mapError(err)
	}
	return linked, nil
}

// UsedByPublishedObject reports whether the live data of a published
// object refers to the asset.
func (r *Assets) UsedByPublishedObject(ctx context.Context, id int64) (bool, error) {
	used, err := r.queries.AssetUsedByPublishedObject(ctx, id)
	if err != nil {
		return false, mapError(err)
	}
	return used, nil
}

// UsedByPublishedPage reports whether a published page may output the
// asset through a property or a selected folder.
func (r *Assets) UsedByPublishedPage(ctx context.Context, id int64) (bool, error) {
	used, err := r.queries.AssetUsedByPublishedPage(ctx, id)
	if err != nil {
		return false, mapError(err)
	}
	return used, nil
}

// SearchGrid runs the studio asset grid: the filtered assets, ordered by
// the whitelisted column and paginated.
func (r *Assets) SearchGrid(ctx context.Context, filter core.AssetGridFilter, limit, offset int32) ([]core.Asset, error) {
	rows, err := r.queries.SearchAssetGrid(ctx, sqlc.SearchAssetGridParams{
		FolderID: filter.FolderID, Term: termPattern(filter.Query), AssetType: filter.Type, TagID: filter.TagID,
		UpdatedFrom: filter.UpdatedFrom, UpdatedTo: filter.UpdatedTo, Missing: filter.Missing,
		Duplicates: filter.Duplicates, LicenseFrom: filter.LicenseFrom, LicenseTo: filter.LicenseTo,
		LinkedIds: filter.LinkedIDs, SortColumn: filter.Sort, SortDirection: filter.Direction,
		PageSize: limit, PageOffset: offset,
	})
	if err != nil {
		return nil, mapError(err)
	}
	return mapAssets(rows), nil
}

// Stats returns the storage figures of every asset (grid size columns).
func (r *Assets) Stats(ctx context.Context) ([]core.AssetStat, error) {
	rows, err := r.queries.ListAssetStats(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	stats := make([]core.AssetStat, 0, len(rows))
	for _, row := range rows {
		stats = append(stats, core.AssetStat{
			ID: row.ID, Path: row.Path, Type: row.Type, SizeBytes: row.SizeBytes,
			VersionsSize: row.VersionsSize, VersionCount: int(row.VersionCount), RenditionsSize: row.RenditionsSize,
		})
	}
	return stats, nil
}

// CountGrid counts the assets matching the grid filters.
func (r *Assets) CountGrid(ctx context.Context, filter core.AssetGridFilter) (int64, error) {
	count, err := r.queries.CountAssetGrid(ctx, sqlc.CountAssetGridParams{
		FolderID: filter.FolderID, Term: termPattern(filter.Query), AssetType: filter.Type, TagID: filter.TagID,
		UpdatedFrom: filter.UpdatedFrom, UpdatedTo: filter.UpdatedTo, Missing: filter.Missing,
		Duplicates: filter.Duplicates, LicenseFrom: filter.LicenseFrom, LicenseTo: filter.LicenseTo,
	})
	if err != nil {
		return 0, mapError(err)
	}
	return count, nil
}

// termPattern wraps a search term into the ILIKE pattern (empty stays
// empty so the query skips the filter).
func termPattern(term string) string {
	if term == "" {
		return ""
	}
	return "%" + term + "%"
}

// InsertAssetVersion stores one asset version.
func (r *Assets) InsertAssetVersion(ctx context.Context, assetID int64, version int, kind, checksum, storageKey string, sizeBytes int64, width, height *int32, userID *int64, metadata json.RawMessage) error {
	err := r.queries.InsertAssetVersion(ctx, sqlc.InsertAssetVersionParams{
		AssetID:    assetID,
		Version:    int32(version),
		Kind:       kind,
		UserID:     userID,
		StorageKey: storageKey,
		Checksum:   checksum,
		SizeBytes:  &sizeBytes,
		Width:      width,
		Height:     height,
		Metadata:   metadata,
	})
	return mapError(err)
}

// AssetVersionsForCleanup returns the versions, newest first, of each asset
// that has more of them than keep.
func (r *Assets) AssetVersionsForCleanup(ctx context.Context, keep int) (map[int64][]core.AssetVersion, map[int64][]versioning.VersionMeta, error) {
	rows, err := r.queries.ListAssetVersionsForCleanup(ctx, int64(keep))
	if err != nil {
		return nil, nil, mapError(err)
	}
	versions, metas := map[int64][]core.AssetVersion{}, map[int64][]versioning.VersionMeta{}
	for _, row := range rows {
		versions[row.AssetID] = append(versions[row.AssetID], core.AssetVersion{AssetID: row.AssetID, Version: int(row.Version), Kind: row.Kind, StorageKey: row.StorageKey})
		metas[row.AssetID] = append(metas[row.AssetID], versioning.VersionMeta{Number: int(row.Version), Kind: row.Kind, CreatedAt: row.CreatedAt.Time})
	}
	return versions, metas, nil
}

// DeleteAssetVersions removes these versions; the newest one stays.
func (r *Assets) DeleteAssetVersions(ctx context.Context, assetID int64, numbers []int) (int64, error) {
	affected, err := r.queries.DeleteAssetVersions(ctx, sqlc.DeleteAssetVersionsParams{AssetID: assetID, Versions: int32Slice(numbers)})
	return affected, mapError(err)
}

// DeleteAssetVersion removes one version; the newest one stays (false).
func (r *Assets) DeleteAssetVersion(ctx context.Context, assetID int64, version int) (bool, error) {
	affected, err := r.queries.DeleteAssetVersion(ctx, sqlc.DeleteAssetVersionParams{AssetID: assetID, Version: int32(version)})
	if err != nil {
		return false, mapError(err)
	}
	return affected > 0, nil
}

// ListAssetVersions returns the version history, newest first.
func (r *Assets) ListAssetVersions(ctx context.Context, assetID int64) ([]core.AssetVersion, error) {
	rows, err := r.queries.ListAssetVersions(ctx, assetID)
	if err != nil {
		return nil, mapError(err)
	}
	versions := make([]core.AssetVersion, 0, len(rows))
	for _, row := range rows {
		versions = append(versions, core.AssetVersion{
			ID:         row.ID,
			AssetID:    row.AssetID,
			Version:    int(row.Version),
			Kind:       row.Kind,
			UserID:     row.UserID,
			StorageKey: row.StorageKey,
			Checksum:   row.Checksum,
			SizeBytes:  derefInt64(row.SizeBytes),
			Width:      row.Width,
			Height:     row.Height,
			Metadata:   row.Metadata,
			CreatedAt:  row.CreatedAt.Time.Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	return versions, nil
}

func mapAsset(row sqlc.Asset) core.Asset {
	return core.Asset{
		ID:         row.ID,
		ParentID:   row.ParentID,
		Filename:   row.Filename,
		Path:       row.Path,
		Type:       row.Type,
		MimeType:   derefString(row.MimeType),
		SizeBytes:  derefInt64(row.SizeBytes),
		Checksum:   derefString(row.Checksum),
		StorageKey: derefString(row.StorageKey),
		Width:      row.Width,
		Height:     row.Height,
		Locked:     row.Locked,
		SortIndex:  row.SortIndex,
		Metadata:   row.Metadata,
		CreatedBy:  row.CreatedBy,
		CreatedAt:  row.CreatedAt.Time.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:  row.UpdatedAt.Time.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func mapAssets(rows []sqlc.Asset) []core.Asset {
	assets := make([]core.Asset, 0, len(rows))
	for _, row := range rows {
		assets = append(assets, mapAsset(row))
	}
	return assets
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func derefInt64(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

// AssetPathsByID skips file metadata and binaries for existence checks.
func (r *Assets) AssetPathsByID(ctx context.Context, ids []int64) (map[int64]string, error) {
	rows, err := r.queries.AssetPathsByID(ctx, ids)
	if err != nil {
		return nil, mapError(err)
	}
	paths := make(map[int64]string, len(rows))
	for _, row := range rows {
		paths[row.ID] = row.Path
	}
	return paths, nil
}
