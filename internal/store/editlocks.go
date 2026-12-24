package store

// Element locks (editor-style edit lock) persistence.

import (
	"context"
	"errors"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// ElementLock is one held edit lock.
type ElementLock struct {
	ElementKind string    `json:"element_kind"`
	ElementID   int64     `json:"element_id"`
	UserID      int64     `json:"user_id"`
	LockedAt    time.Time `json:"locked_at"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// EditLocks provides the lock persistence.
type EditLocks struct {
	queries *sqlc.Queries
}

func NewEditLocks(queries *sqlc.Queries) *EditLocks {
	return &EditLocks{queries: queries}
}

// Get returns nil when no (unexpired) lock exists.
func (r *EditLocks) Get(ctx context.Context, kind string, id int64) (*ElementLock, error) {
	row, err := r.queries.GetElementLock(ctx, sqlc.GetElementLockParams{
		ElementKind: kind, ElementID: id,
	})
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	lock := mapLock(row)
	// Expired locks read as free (the janitor deletes them lazily).
	if lock.ExpiresAt.Before(time.Now()) {
		return nil, nil
	}
	return &lock, nil
}

// Acquire takes or renews the lock for a user; core.ErrConflict when
// another user holds it.
func (r *EditLocks) Acquire(ctx context.Context, kind string, id int64, userID int64, ttlMinutes int) (*ElementLock, error) {
	return r.acquire(ctx, kind, id, userID, ttlMinutes, false)
}

func (r *EditLocks) Takeover(ctx context.Context, kind string, id, userID int64, ttlMinutes int) (*ElementLock, error) {
	return r.acquire(ctx, kind, id, userID, ttlMinutes, true)
}

func (r *EditLocks) acquire(ctx context.Context, kind string, id, userID int64, ttlMinutes int, takeover bool) (*ElementLock, error) {
	// Single conditional upsert: insert, or update only when the
	// row is ours or expired. A concurrent holder therefore cannot
	// be overwritten between check and write.
	row, err := r.queries.UpsertElementLock(ctx, sqlc.UpsertElementLockParams{
		ElementKind: kind,
		ElementID:   id,
		UserID:      userID,
		Takeover:    takeover, Column4: int32(ttlMinutes),
	})
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, &ConflictError{Message: "The element is currently being edited by another user."}
		}
		return nil, mapError(err)
	}
	lock := mapLock(row)
	return &lock, nil
}

// Release removes the lock when the user owns it; reports whether a
// lock was removed.
func (r *EditLocks) Release(ctx context.Context, kind string, id int64, userID int64) (bool, error) {
	affected, err := r.queries.DeleteElementLock(ctx, sqlc.DeleteElementLockParams{
		ElementKind: kind, ElementID: id, UserID: userID,
	})
	if err != nil {
		return false, mapError(err)
	}
	return affected > 0, nil
}

// DeleteForElement removes the lock of a deleted element.
func (r *EditLocks) DeleteForElement(ctx context.Context, kind string, id int64) error {
	_, err := r.queries.DeleteLocksForElement(ctx, sqlc.DeleteLocksForElementParams{
		ElementKind: kind, ElementID: id,
	})
	return mapError(err)
}

// DeleteExpired removes expired locks (janitor call).
func (r *EditLocks) DeleteExpired(ctx context.Context) (int64, error) {
	affected, err := r.queries.DeleteExpiredLocks(ctx)
	if err != nil {
		return 0, mapError(err)
	}
	return affected, nil
}

func mapLock(row sqlc.ElementLock) ElementLock {
	return ElementLock{
		ElementKind: row.ElementKind,
		ElementID:   row.ElementID,
		UserID:      row.UserID,
		LockedAt:    row.LockedAt.Time,
		ExpiresAt:   row.ExpiresAt.Time,
	}
}

// CheckEditors checks the entire authorized subtree before delete hooks or recycling.
func checkEditors(ctx context.Context, q *sqlc.Queries, kind string, ids []int64, writer int64) error {
	busy, err := q.HasForeignEditor(ctx, sqlc.HasForeignEditorParams{ElementKind: kind, Ids: ids, Writer: writer})
	if err != nil {
		return mapError(err)
	}
	if busy {
		return &ConflictError{Message: "The element is currently being edited by another user."}
	}
	return nil
}
func (r *Assets) CheckEditors(ctx context.Context, ids []int64, writer int64) error {
	return checkEditors(ctx, r.queries, core.ElementKindAsset, ids, writer)
}
func (r *Objects) CheckEditors(ctx context.Context, ids []int64, writer int64) error {
	return checkEditors(ctx, r.queries, core.ElementKindObject, ids, writer)
}
func (r *Documents) CheckEditors(ctx context.Context, ids []int64, writer int64) error {
	return checkEditors(ctx, r.queries, core.ElementKindDocument, ids, writer)
}
