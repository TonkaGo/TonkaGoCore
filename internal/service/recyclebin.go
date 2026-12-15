package service

// RecycleBinService restores and purges deleted elements (editor
// style): the element services write snapshots into the bin before the
// tree row is removed; restore recreates the element at its original
// parent (or root when the parent is gone).

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/tonkago/tonkago/internal/core"
)

// RecycleBinStore is the persistence the service needs.
type RecycleBinStore interface {
	List(ctx context.Context) ([]core.RecycleBinEntry, error)
	ListExpired(ctx context.Context, cutoff time.Time) ([]core.RecycleBinEntry, error)
	Get(ctx context.Context, id int64) (*core.RecycleBinEntry, error)
	Delete(ctx context.Context, id int64) error
	PathOccupied(ctx context.Context, kind, path string) (bool, error)
}

// ElementRestorer recreates one element from a bin payload (wired in
// app.go; each closure returns the new element's path; userID is the
// restoring user for created_by audit fields).
type ElementRestorer func(ctx context.Context, kind, elementType, payload string, userID int64) (newPath string, err error)

// RecycleBinService implements list/restore/purge.
type RecycleBinService struct {
	store     RecycleBinStore
	restorers map[string]ElementRestorer
}

// NewRecycleBinService wires the service (restorers optional).
func NewRecycleBinService(store RecycleBinStore, restorers map[string]ElementRestorer) *RecycleBinService {
	return &RecycleBinService{store: store, restorers: restorers}
}

// List returns the bin entries (any authenticated studio user).
func (s *RecycleBinService) List(ctx context.Context, access core.UserAccess) ([]core.RecycleBinEntry, error) {
	if !access.IsAdmin {
		return nil, core.ErrForbidden
	}
	return s.store.List(ctx)
}

// Restore recreates the element of a bin entry at its original parent
// (root when the parent is gone); the bin entry is removed afterwards.
func (s *RecycleBinService) Restore(ctx context.Context, access core.UserAccess, binID int64) (core.RecycleBinEntry, error) {
	if !access.IsAdmin {
		return core.RecycleBinEntry{}, core.ErrForbidden
	}
	entry, err := s.store.Get(ctx, binID)
	if err != nil {
		return core.RecycleBinEntry{}, err
	}
	if entry == nil {
		return core.RecycleBinEntry{}, core.ErrNotFound
	}
	restorer, ok := s.restorers[entry.ElementKind]
	if !ok {
		return core.RecycleBinEntry{}, fmt.Errorf("%w: kein Restore für %s", core.ErrConflict, entry.ElementKind)
	}
	var payload map[string]any
	if err := json.Unmarshal(entry.Payload, &payload); err != nil {
		return core.RecycleBinEntry{}, fmt.Errorf("payload: %w", err)
	}
	// The original parent must exist (restore at root otherwise) and
	// the target path must be free.
	parentID := int64FromAny(payload["parent_id"])
	if parentID > 0 {
		occupied, err := s.store.PathOccupied(ctx, entry.ElementKind, entry.Path)
		if err != nil {
			return core.RecycleBinEntry{}, err
		}
		if occupied {
			return core.RecycleBinEntry{}, fmt.Errorf("%w: %s existiert bereits", core.ErrConflict, entry.Path)
		}
	}
	newPath, err := restorer(ctx, entry.ElementKind, entry.ElementType, string(entry.Payload), access.UserID)
	if err != nil {
		return core.RecycleBinEntry{}, err
	}
	if err := s.store.Delete(ctx, binID); err != nil {
		return core.RecycleBinEntry{}, err
	}
	entry.Path = newPath
	return *entry, nil
}

// Purge removes a bin entry for good.
func (s *RecycleBinService) Purge(ctx context.Context, access core.UserAccess, binID int64) error {
	if !access.IsAdmin {
		return core.ErrForbidden
	}
	return s.store.Delete(ctx, binID)
}

// int64FromAny extracts an int64 from a decoded JSON value (missing or
// wrong type → 0).
func int64FromAny(value any) int64 {
	switch typed := value.(type) {
	case float64:
		return int64(typed)
	case int64:
		return typed
	case int:
		return int64(typed)
	case json.Number:
		number, _ := typed.Int64()
		return number
	}
	return 0
}

// CleanupExpired purges bin entries older than cutoff (dryRun
// only counts them). Returns the number of purged entries.
func (s *RecycleBinService) CleanupExpired(ctx context.Context, cutoff time.Time, dryRun bool) (int, error) {
	entries, err := s.store.ListExpired(ctx, cutoff)
	if err != nil {
		return 0, err
	}
	if dryRun {
		return len(entries), nil
	}
	for _, entry := range entries {
		if err := s.store.Delete(ctx, entry.ID); err != nil {
			return 0, err
		}
	}
	return len(entries), nil
}
