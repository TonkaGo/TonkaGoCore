package service

// EditLockService (ReferenceCMS-style): one advisory lock per element held
// by the user editing it. The studio acquires the lock on the first
// edit, renews it periodically and releases it on unmount; a foreign
// lock surfaces in the UI as a confirm dialog (Take over / Abort).

import (
	"context"
	"fmt"
	"time"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store"
)

// EditLockTTL is the lock lifetime; renewal happens well below it.
const EditLockTTL = 10 * time.Minute

// EditLockStore is the persistence the service needs.
type EditLockStore interface {
	Get(ctx context.Context, kind string, id int64) (*store.ElementLock, error)
	Acquire(ctx context.Context, kind string, id int64, userID int64, ttlMinutes int) (*store.ElementLock, error)
	Release(ctx context.Context, kind string, id int64, userID int64) (bool, error)
	ForceRelease(ctx context.Context, kind string, id int64) error
	DeleteForElement(ctx context.Context, kind string, id int64) error
}

// EditLockView is the API shape of a held lock.
type EditLockView struct {
	Locked   bool       `json:"locked"`
	Mine     bool       `json:"mine"`
	UserID   int64      `json:"user_id,omitempty"`
	Username string     `json:"username,omitempty"`
	LockedAt *time.Time `json:"locked_at,omitempty"`
}

// ElementPathLoader loads one element with the caller's rights and
// returns its path (wired from the three element services).
type ElementPathLoader func(ctx context.Context, access core.UserAccess, kind string, id int64) (string, error)

// EditLockService implements the lock flow.
type EditLockService struct {
	store  EditLockStore
	users  UserNameLookup
	loader ElementPathLoader
}

// UserNameLookup resolves the lock holder's name for the UI.
type UserNameLookup interface {
	Username(ctx context.Context, id int64) (string, error)
}

// UserNameLookupFunc adapts a function to UserNameLookup.
type UserNameLookupFunc func(ctx context.Context, id int64) (string, error)

// Username implements the interface.
func (f UserNameLookupFunc) Username(ctx context.Context, id int64) (string, error) {
	return f(ctx, id)
}

// NewEditLockService wires the service; the user lookup is optional
// (the holder name is then empty), the element loader resolves rights.
func NewEditLockService(store EditLockStore, users UserNameLookup, loader ElementPathLoader) *EditLockService {
	return &EditLockService{store: store, users: users, loader: loader}
}

// Get reports the current lock state (view right required, same as
// reading the element).
func (s *EditLockService) Get(ctx context.Context, access core.UserAccess, userID int64, kind string, id int64) (EditLockView, error) {
	if err := s.requireView(ctx, access, kind, id); err != nil {
		return EditLockView{}, err
	}
	lock, err := s.store.Get(ctx, kind, id)
	if err != nil {
		return EditLockView{}, err
	}
	if lock == nil {
		return EditLockView{Locked: false}, nil
	}
	view := EditLockView{
		Locked:   true,
		Mine:     lock.UserID == userID,
		UserID:   lock.UserID,
		LockedAt: &lock.LockedAt,
	}
	if s.users != nil {
		if name, err := s.users.Username(ctx, lock.UserID); err == nil {
			view.Username = name
		}
	}
	return view, nil
}

// Acquire takes or renews the lock (save right required). A foreign
// lock answers core.ErrConflict with the holder in the message — the
// UI turns that into the confirm dialog.
func (s *EditLockService) Acquire(ctx context.Context, access core.UserAccess, userID int64, kind string, id int64) (*store.ElementLock, error) {
	if err := s.requireSave(ctx, access, kind, id); err != nil {
		return nil, err
	}
	return s.store.Acquire(ctx, kind, id, userID, int(EditLockTTL.Minutes()))
}

// Release drops the caller's own lock (idempotent).
func (s *EditLockService) Release(ctx context.Context, userID int64, kind string, id int64) error {
	if !core.ValidElementKind(kind) {
		return fmt.Errorf("%w: unbekannter Elementtyp %s", core.ErrInvalid, kind)
	}
	_, err := s.store.Release(ctx, kind, id, userID)
	return err
}

// Takeover releases a foreign lock and immediately re-acquires it for
// the caller (save right required; the UI asks the user first).
func (s *EditLockService) Takeover(ctx context.Context, access core.UserAccess, userID int64, kind string, id int64) (*store.ElementLock, error) {
	if err := s.requireSave(ctx, access, kind, id); err != nil {
		return nil, err
	}
	if err := s.store.ForceRelease(ctx, kind, id); err != nil {
		return nil, err
	}
	return s.store.Acquire(ctx, kind, id, userID, int(EditLockTTL.Minutes()))
}

// CleanupElement removes the lock of a deleted element (wired as
// extrasCleaner).
func (s *EditLockService) CleanupElement(ctx context.Context, kind string, id int64) error {
	if !core.ValidElementKind(kind) {
		return nil
	}
	return s.store.DeleteForElement(ctx, kind, id)
}

// CleanupExpired removes expired locks (janitor call in the serve
// loop).
func (s *EditLockService) CleanupExpired(ctx context.Context) (int64, error) {
	expirer, ok := s.store.(interface {
		DeleteExpired(ctx context.Context) (int64, error)
	})
	if !ok {
		return 0, nil
	}
	return expirer.DeleteExpired(ctx)
}

// requireView loads the element with the caller's rights.
func (s *EditLockService) requireView(ctx context.Context, access core.UserAccess, kind string, id int64) error {
	_, err := s.loadElement(ctx, access, kind, id)
	return err
}

// requireSave loads the element and checks the save right.
func (s *EditLockService) requireSave(ctx context.Context, access core.UserAccess, kind string, id int64) error {
	path, err := s.loadElement(ctx, access, kind, id)
	if err != nil {
		return err
	}
	return requireRight(access, elementCoreKind(kind), path, core.RightSave)
}

// loadElement resolves the element path (rights enforced by the
// loader).
func (s *EditLockService) loadElement(ctx context.Context, access core.UserAccess, kind string, id int64) (string, error) {
	if !core.ValidElementKind(kind) {
		return "", fmt.Errorf("%w: unbekannter Elementtyp %s", core.ErrInvalid, kind)
	}
	return s.loader(ctx, access, kind, id)
}
