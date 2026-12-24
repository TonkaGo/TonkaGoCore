package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// Users provides user persistence.
type Users struct {
	queries *sqlc.Queries
}

// PasswordHash returns the stored PHC hash of a user (session stamp
// comparison; missing rows map to ErrNotFound).
func (r *Users) PasswordHash(ctx context.Context, id int64) (string, error) {
	row, err := r.queries.GetUserPasswordHash(ctx, id)
	if err != nil {
		return "", mapError(err)
	}
	return row, nil
}

func NewUsers(queries *sqlc.Queries) *Users {
	return &Users{queries: queries}
}

// Create inserts a user and returns the stored row.
func (r *Users) Create(ctx context.Context, user core.NewUser) (core.User, error) {
	row, err := r.queries.CreateUser(ctx, sqlc.CreateUserParams{
		Username:     user.Username,
		Email:        user.Email,
		PasswordHash: user.PasswordHash,
		DisplayName:  user.DisplayName,
		Language:     user.Language,
		IsAdmin:      user.IsAdmin,
	})
	if err != nil {
		return core.User{}, mapError(err)
	}
	return mapUser(row), nil
}

// FindByID returns nil when no user has that primary key.
func (r *Users) FindByID(ctx context.Context, id int64) (*core.User, error) {
	row, err := r.queries.FindUserByID(ctx, id)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapUser(row)
	return &mapped, nil
}

// FindByUsername returns nil when no user has that username.
func (r *Users) FindByUsername(ctx context.Context, username string) (*core.User, error) {
	row, err := r.queries.FindUserByUsername(ctx, username)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapUser(row)
	return &mapped, nil
}

// List returns all users ordered by username.
func (r *Users) List(ctx context.Context) ([]core.User, error) {
	rows, err := r.queries.ListUsers(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	users := make([]core.User, 0, len(rows))
	for _, row := range rows {
		users = append(users, mapUser(row))
	}
	return users, nil
}

// UpdatePassword replaces a user's password hash; core.ErrNotFound when the user
// is missing.
func (r *Users) UpdatePassword(ctx context.Context, id int64, passwordHash string) error {
	affected, err := r.queries.UpdateUserPassword(ctx, sqlc.UpdateUserPasswordParams{
		ID:           id,
		PasswordHash: passwordHash,
	})
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

func (r *Users) ChangeOwnPassword(ctx context.Context, id int64, oldHash, newHash string) error {
	affected, err := r.queries.ChangeOwnPassword(ctx, sqlc.ChangeOwnPasswordParams{ID: id, OldHash: oldHash, NewHash: newHash})
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrConflict
	}
	return nil
}

// RecordLogin stores the time of a successful login; core.ErrNotFound when the
// user is missing.
func (r *Users) RecordLogin(ctx context.Context, id int64) error {
	affected, err := r.queries.RecordUserLogin(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// CountActiveAdmins reports how many active admins exist (guard
// against deactivating the last one).
func (r *Users) CountActiveAdmins(ctx context.Context) (int64, error) {
	count, err := r.queries.CountActiveAdmins(ctx)
	if err != nil {
		return 0, mapError(err)
	}
	return count, nil
}

// Update changes profile fields and the active flag; ErrNotFound when the
// user is missing.
func (r *Users) Update(ctx context.Context, id int64, email, displayName, language string, active bool) (core.User, error) {
	row, err := r.queries.UpdateUserProfile(ctx, sqlc.UpdateUserProfileParams{
		ID:          id,
		Email:       email,
		DisplayName: displayName,
		Language:    language,
		Active:      active,
	})
	if err != nil {
		return core.User{}, mapError(err)
	}
	return mapUser(row), nil
}

func (r *Users) UpdateOwnProfile(ctx context.Context, id int64, email, displayName, language string) (core.User, error) {
	row, err := r.queries.UpdateOwnUserProfile(ctx, sqlc.UpdateOwnUserProfileParams{
		ID: id, Email: email, DisplayName: displayName, Language: language,
	})
	if err != nil {
		return core.User{}, mapError(err)
	}
	return mapUser(row), nil
}

// SetRailPinned stores the user's pinned studio rail keys (ordered
// JSON list); ErrNotFound when the user is missing.
func (r *Users) SetRailPinned(ctx context.Context, id int64, pinned []string) error {
	affected, err := r.queries.SetUserRailPinned(ctx, sqlc.SetUserRailPinnedParams{
		ID:         id,
		RailPinned: core.RailPinnedJSON(pinned),
	})
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// SetOpenTabs stores the user's persisted studio tabs (ordered
// list plus active key) and the persist switch; ErrNotFound when
// the user is missing.
func (r *Users) SetOpenTabs(ctx context.Context, id int64, tabs []core.StoredTab, active string, persist bool) error {
	affected, err := r.queries.SetUserOpenTabs(ctx, sqlc.SetUserOpenTabsParams{
		ID:          id,
		OpenTabs:    core.OpenTabsJSON(tabs, active),
		PersistTabs: persist,
	})
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// SetPerspective stores the user's default studio area;
// ErrNotFound when the user is missing.
func (r *Users) SetPerspective(ctx context.Context, id int64, perspective string) error {
	affected, err := r.queries.SetUserPerspective(ctx, sqlc.SetUserPerspectiveParams{
		ID:          id,
		Perspective: perspective,
	})
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// SetAvatar stores the encoded profile picture with its hash.
func (r *Users) SetAvatar(ctx context.Context, id int64, image []byte, hash string) error {
	return oneRow(r.queries.SetUserAvatar(ctx, sqlc.SetUserAvatarParams{ID: id, Image: image, Hash: hash}))
}

// DeleteAvatar removes the profile picture.
func (r *Users) DeleteAvatar(ctx context.Context, id int64) error {
	return oneRow(r.queries.DeleteUserAvatar(ctx, id))
}

// Avatar returns the profile picture; ErrNotFound without one.
func (r *Users) Avatar(ctx context.Context, id int64) ([]byte, error) {
	image, err := r.queries.GetUserAvatar(ctx, id)
	return image, mapError(err)
}

func oneRow(affected int64, err error) error {
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

func mapUser(row sqlc.User) core.User {
	var lastLogin *time.Time
	if row.LastLoginAt.Valid {
		timeValue := row.LastLoginAt.Time
		lastLogin = &timeValue
	}
	var railPinned []string
	if len(row.RailPinned) > 0 {
		_ = json.Unmarshal(row.RailPinned, &railPinned)
	}
	if railPinned == nil {
		railPinned = []string{}
	}
	var openTabs []core.StoredTab
	var activeTab string
	if len(row.OpenTabs) > 0 {
		var stored struct {
			Tabs   []core.StoredTab `json:"tabs"`
			Active string           `json:"active"`
		}
		if err := json.Unmarshal(row.OpenTabs, &stored); err == nil {
			openTabs = stored.Tabs
			activeTab = stored.Active
		}
	}
	if openTabs == nil {
		openTabs = []core.StoredTab{}
	}
	return core.User{
		ID:                    row.ID,
		Username:              row.Username,
		Email:                 row.Email,
		PasswordHash:          row.PasswordHash,
		DisplayName:           row.DisplayName,
		Language:              row.Language,
		IsAdmin:               row.IsAdmin,
		Active:                row.Active,
		Perspective:           row.Perspective,
		RailPinned:            railPinned,
		OpenTabs:              openTabs,
		ActiveTab:             activeTab,
		PersistTabs:           row.PersistTabs,
		AvatarHash:            row.AvatarHash,
		TwoFAEmailEnabled:     row.TwofaEmailEnabled,
		PasswordLoginDisabled: row.PasswordLoginDisabled,
		LastLoginAt:           lastLogin,
		CreatedAt:             row.CreatedAt.Time,
		UpdatedAt:             row.UpdatedAt.Time,
	}
}
