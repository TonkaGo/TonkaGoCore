package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// Versions provides the unified version history and autosave drafts
// (ARCHITECTURE.md §5.7).
type Versions struct {
	queries *sqlc.Queries
}

func NewVersions(queries *sqlc.Queries) *Versions {
	return &Versions{queries: queries}
}

// Insert stores a version; the caller allocates the number and content
// hash inside the same transaction as the element change.
func (r *Versions) Insert(ctx context.Context, version versioning.Version) (versioning.Version, error) {
	row, err := r.queries.InsertVersion(ctx, sqlc.InsertVersionParams{
		ElementType:   string(version.ElementType),
		ElementID:     version.ElementID,
		VersionNumber: int32(version.Number),
		Kind:          version.Kind,
		UserID:        version.UserID,
		ActorKind:     version.ActorKind,
		Note:          version.Note,
		RestoredFrom:  int32Ptr(version.RestoredFrom),
		SchemaVersion: int32(version.SchemaVersion),
		ContentHash:   version.ContentHash,
		Snapshot:      version.Snapshot,
		Pinned:        version.Pinned,
	})
	if err != nil {
		return versioning.Version{}, mapError(err)
	}
	return mapVersion(row), nil
}

// Get returns nil when the version does not exist.
func (r *Versions) Get(ctx context.Context, elementType core.ElementType, elementID int64, number int) (*versioning.Version, error) {
	row, err := r.queries.GetVersion(ctx, sqlc.GetVersionParams{
		ElementType:   string(elementType),
		ElementID:     elementID,
		VersionNumber: int32(number),
	})
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapVersion(row)
	return &mapped, nil
}

// List returns the version history, newest first.
func (r *Versions) List(ctx context.Context, elementType core.ElementType, elementID int64) ([]versioning.Version, error) {
	rows, err := r.queries.ListVersions(ctx, sqlc.ListVersionsParams{
		ElementType: string(elementType),
		ElementID:   elementID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	versions := make([]versioning.Version, 0, len(rows))
	for _, row := range rows {
		versions = append(versions, mapVersion(row))
	}
	return versions, nil
}

// ListForCleanup returns the metadata the cleanup rule evaluates.
func (r *Versions) ListForCleanup(ctx context.Context, elementType core.ElementType, elementID int64) ([]versioning.VersionMeta, error) {
	rows, err := r.queries.ListVersionsForCleanup(ctx, sqlc.ListVersionsForCleanupParams{
		ElementType: string(elementType),
		ElementID:   elementID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	metas := make([]versioning.VersionMeta, 0, len(rows))
	for _, row := range rows {
		metas = append(metas, versioning.VersionMeta{
			Number:      int(row.VersionNumber),
			Kind:        row.Kind,
			Pinned:      row.Pinned,
			CreatedAt:   row.CreatedAt.Time,
			ContentHash: row.ContentHash,
		})
	}
	return metas, nil
}

// Delete removes exactly the given version numbers and reports how many
// rows went away.
func (r *Versions) Delete(ctx context.Context, elementType core.ElementType, elementID int64, numbers []int) (int64, error) {
	if len(numbers) == 0 {
		return 0, nil
	}
	affected, err := r.queries.DeleteVersions(ctx, sqlc.DeleteVersionsParams{
		ElementType: string(elementType),
		ElementID:   elementID,
		Column3:     int32Slice(numbers),
	})
	if err != nil {
		return 0, mapError(err)
	}
	return affected, nil
}

// DeleteOne removes one version unless it is protected (newest, newest
// published, pinned, scheduled); false = nothing was deleted.
func (r *Versions) DeleteOne(ctx context.Context, elementType core.ElementType, elementID int64, number int) (bool, error) {
	affected, err := r.queries.DeleteVersion(ctx, sqlc.DeleteVersionParams{
		ElementType: string(elementType), ElementID: elementID, VersionNumber: int32(number),
	})
	if err != nil {
		return false, mapError(err)
	}
	return affected > 0, nil
}

// DeleteAll removes every version of an element (element deletion, §5.7
// rule 11) and reports how many rows went away.
func (r *Versions) DeleteAll(ctx context.Context, elementType core.ElementType, elementID int64) (int64, error) {
	affected, err := r.queries.DeleteAllVersions(ctx, sqlc.DeleteAllVersionsParams{
		ElementType: string(elementType),
		ElementID:   elementID,
	})
	if err != nil {
		return 0, mapError(err)
	}
	return affected, nil
}

// UpsertDraft stores the autosave draft of one user for one element.
func (r *Versions) UpsertDraft(ctx context.Context, draft versioning.Draft) error {
	var baseVersion *int32
	if draft.BaseVersion != nil {
		value := int32(*draft.BaseVersion)
		baseVersion = &value
	}
	return mapError(r.queries.UpsertDraft(ctx, sqlc.UpsertDraftParams{
		ElementType: string(draft.ElementType),
		ElementID:   draft.ElementID,
		UserID:      draft.UserID,
		BaseVersion: baseVersion,
		Snapshot:    draft.Snapshot,
	}))
}

// GetDraft returns nil when the user has no draft for the element.
func (r *Versions) GetDraft(ctx context.Context, elementType core.ElementType, elementID, userID int64) (*versioning.Draft, error) {
	row, err := r.queries.GetDraft(ctx, sqlc.GetDraftParams{
		ElementType: string(elementType),
		ElementID:   elementID,
		UserID:      userID,
	})
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	var baseVersion *int
	if row.BaseVersion != nil {
		value := int(*row.BaseVersion)
		baseVersion = &value
	}
	return &versioning.Draft{
		ElementType: core.ElementType(row.ElementType),
		ElementID:   row.ElementID,
		UserID:      row.UserID,
		BaseVersion: baseVersion,
		Snapshot:    row.Snapshot,
		UpdatedAt:   row.UpdatedAt.Time,
	}, nil
}

// DeleteDraft removes one user's draft and reports whether it existed.
func (r *Versions) DeleteDraft(ctx context.Context, elementType core.ElementType, elementID, userID int64) (bool, error) {
	affected, err := r.queries.DeleteDraft(ctx, sqlc.DeleteDraftParams{
		ElementType: string(elementType),
		ElementID:   elementID,
		UserID:      userID,
	})
	if err != nil {
		return false, mapError(err)
	}
	return affected > 0, nil
}

// DeleteDraftBefore removes the user's draft when it is not newer than
// the given instant (the created time of the version that replaces it);
// a concurrent newer autosave draft survives.
func (r *Versions) DeleteDraftBefore(ctx context.Context, elementType core.ElementType, elementID, userID int64, before time.Time) (bool, error) {
	affected, err := r.queries.DeleteDraftBefore(ctx, sqlc.DeleteDraftBeforeParams{
		ElementType: string(elementType),
		ElementID:   elementID,
		UserID:      userID,
		UpdatedAt:   pgtype.Timestamptz{Time: before, Valid: true},
	})
	if err != nil {
		return false, mapError(err)
	}
	return affected > 0, nil
}

// DeleteDraftsForElement removes all drafts of an element (element
// deletion) and reports how many rows went away.
func (r *Versions) DeleteDraftsForElement(ctx context.Context, elementType core.ElementType, elementID int64) (int64, error) {
	affected, err := r.queries.DeleteDraftsForElement(ctx, sqlc.DeleteDraftsForElementParams{
		ElementType: string(elementType),
		ElementID:   elementID,
	})
	if err != nil {
		return 0, mapError(err)
	}
	return affected, nil
}

// DeleteStaleDrafts removes drafts older than the given number of days
// (cleanup job) and reports how many rows went away.
func (r *Versions) DeleteStaleDrafts(ctx context.Context, days int) (int64, error) {
	affected, err := r.queries.DeleteStaleDrafts(ctx, int32(days))
	if err != nil {
		return 0, mapError(err)
	}
	return affected, nil
}

// ListVersionedElements returns every element that has versions, for the
// cleanup job.
func (r *Versions) ListVersionedElements(ctx context.Context) ([]versioning.VersionedElement, error) {
	rows, err := r.queries.ListVersionedElements(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	elements := make([]versioning.VersionedElement, 0, len(rows))
	for _, row := range rows {
		elements = append(elements, versioning.VersionedElement{
			ElementType: core.ElementType(row.ElementType),
			ElementID:   row.ElementID,
		})
	}
	return elements, nil
}

func mapVersion(row sqlc.Version) versioning.Version {
	return versioning.Version{
		ID:            row.ID,
		ElementType:   core.ElementType(row.ElementType),
		ElementID:     row.ElementID,
		Number:        int(row.VersionNumber),
		Kind:          row.Kind,
		UserID:        row.UserID,
		ActorKind:     row.ActorKind,
		Note:          row.Note,
		RestoredFrom:  intPtr(row.RestoredFrom),
		SchemaVersion: int(row.SchemaVersion),
		ContentHash:   row.ContentHash,
		Snapshot:      row.Snapshot,
		Pinned:        row.Pinned,
		CreatedAt:     row.CreatedAt.Time,
	}
}

func intPtr(value *int32) *int {
	if value == nil {
		return nil
	}
	mapped := int(*value)
	return &mapped
}

func int32Ptr(value *int) *int32 {
	if value == nil {
		return nil
	}
	mapped := int32(*value)
	return &mapped
}

func int32Slice(values []int) []int32 {
	mapped := make([]int32, 0, len(values))
	for _, value := range values {
		mapped = append(mapped, int32(value))
	}
	return mapped
}
