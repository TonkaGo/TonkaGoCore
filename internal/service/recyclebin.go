package service

// RecycleBinService restores and purges deleted elements (editor
// style): the element services write snapshots into the bin before the
// tree row is removed; restore recreates the element at its original
// parent.

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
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

// List returns the bin entries (administrators only).
func (s *RecycleBinService) List(ctx context.Context, access core.UserAccess) ([]core.RecycleBinEntry, error) {
	if !access.IsAdmin {
		return nil, core.ErrForbidden
	}
	return s.store.List(ctx)
}

// Restore recreates the element of a bin entry at its original parent
// and removes the entry after successful creation.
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
	var snapshot struct {
		ID                  int64
		Type                string
		Path, Key, Filename string
		ParentID            *int64
	}
	if err := json.Unmarshal(entry.Payload, &snapshot); err != nil {
		return core.RecycleBinEntry{}, fmt.Errorf("payload: %w", err)
	}
	key := snapshot.Key
	if entry.ElementKind == core.ElementKindAsset {
		key = snapshot.Filename
	}
	if entry.ElementID <= 0 || snapshot.ID != entry.ElementID || snapshot.Type != entry.ElementType || snapshot.Path != entry.Path || key != entry.KeyName || path.Base(entry.Path) != key ||
		!path.IsAbs(entry.Path) || path.Clean(entry.Path) != entry.Path ||
		(snapshot.ParentID == nil && path.Dir(entry.Path) != "/") {
		return core.RecycleBinEntry{}, core.ErrConflict
	}
	occupied, err := s.store.PathOccupied(ctx, entry.ElementKind, entry.Path)
	if err != nil {
		return core.RecycleBinEntry{}, err
	}
	if occupied {
		return core.RecycleBinEntry{}, fmt.Errorf("%w: %s existiert bereits", core.ErrConflict, entry.Path)
	}
	newPath, err := restorer(core.WithRecycleRestore(ctx, *entry), entry.ElementKind, entry.ElementType, string(entry.Payload), access.UserID)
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
