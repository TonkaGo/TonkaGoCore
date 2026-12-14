package service

import (
	"context"
	"fmt"
	"net/mail"
	"regexp"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
)

// Permission guarding user management (ARCHITECTURE.md §5.1).
const PermissionUsersManage = "users.manage"

// UserAdminStore is the persistence the user administration needs.
type UserAdminStore interface {
	List(ctx context.Context) ([]core.User, error)
	Create(ctx context.Context, user core.NewUser) (core.User, error)
	FindByID(ctx context.Context, id int64) (*core.User, error)
	Update(ctx context.Context, id int64, email, displayName, language string, active bool) (core.User, error)
	UpdatePassword(ctx context.Context, id int64, passwordHash string) error
	SetPerspective(ctx context.Context, id int64, perspective string) error
	SetRailPinned(ctx context.Context, id int64, pinned []string) error
	UpdateOwnProfile(ctx context.Context, id int64, email, displayName, language string) (core.User, error)
}

// UserService implements the user administration for the
// Verwaltungsbereich. Every operation requires the users.manage
// permission (default deny).
type UserService struct {
	users UserAdminStore
}

func NewUserService(users UserAdminStore) *UserService {
	return &UserService{users: users}
}

// List returns all users ordered by username.
func (s *UserService) List(ctx context.Context, access core.UserAccess) ([]core.User, error) {
	if !access.HasPermission(PermissionUsersManage) {
		return nil, core.ErrForbidden
	}
	return s.users.List(ctx)
}

// Create adds a user with a hashed initial password.
func (s *UserService) Create(ctx context.Context, access core.UserAccess, username, email, displayName, password, language string, isAdmin bool) (core.User, error) {
	if !access.HasPermission(PermissionUsersManage) {
		return core.User{}, core.ErrForbidden
	}
	if isAdmin && !access.IsAdmin {
		return core.User{}, core.ErrForbidden
	}
	if err := DefaultPasswordPolicy.Validate(password, username, email); err != nil {
		if policyErr, ok := err.(*PasswordPolicyError); ok {
			return core.User{}, &ValidationError{Message: policyErr.Message, Fields: map[string][]string{"password": {policyErr.Code}}}
		}
		return core.User{}, err
	}
	passwordHash, err := HashPassword(password)
	if err != nil {
		return core.User{}, err
	}
	return s.users.Create(ctx, core.NewUser{
		Username:     username,
		Email:        email,
		PasswordHash: passwordHash,
		DisplayName:  displayName,
		Language:     languageOrDefault(language),
		IsAdmin:      isAdmin,
	})
}

// Get returns a user; it requires users.manage.
func (s *UserService) Get(ctx context.Context, access core.UserAccess, id int64) (*core.User, error) {
	if !access.HasPermission(PermissionUsersManage) {
		return nil, core.ErrForbidden
	}
	return s.users.FindByID(ctx, id)
}

// Update changes profile fields and the active flag; username and admin
// flag stay untouched.
func (s *UserService) Update(ctx context.Context, access core.UserAccess, id int64, email, displayName, language string, active bool) (core.User, error) {
	if !access.HasPermission(PermissionUsersManage) {
		return core.User{}, core.ErrForbidden
	}
	return s.users.Update(ctx, id, email, displayName, language, active)
}

func (s *UserService) UpdateOwnProfile(ctx context.Context, userID int64, email, displayName, language string) (core.User, error) {
	email, displayName, language = strings.TrimSpace(email), strings.TrimSpace(displayName), strings.TrimSpace(language)
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || displayName == "" || language == "" {
		return core.User{}, fmt.Errorf("%w: gültige E-Mail, Anzeigename und Sprache sind erforderlich", core.ErrInvalid)
	}
	return s.users.UpdateOwnProfile(ctx, userID, email, displayName, language)
}

// MaxRailPinned caps the per-user rail list so a client cannot grow
// unbounded state through repeated pinning.
const MaxRailPinned = 64

// railKeyPattern constrains a pinned key to the shared key shape the
// studio builds (kind-prefixed, url-safe segments).
var railKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9:._/-]{0,127}$`)

// SetRailPinned stores the user's ordered rail pin list; users may
// set their own, admins any. Keys are deduplicated; unknown shapes
// are refused so the stored list stays renderable.
func (s *UserService) SetRailPinned(ctx context.Context, access core.UserAccess, id int64, pinned []string) error {
	if access.UserID != id && !access.HasPermission(PermissionUsersManage) {
		return core.ErrForbidden
	}
	if len(pinned) > MaxRailPinned {
		return fmt.Errorf("%w: höchstens %d angeheftete Einträge", core.ErrInvalid, MaxRailPinned)
	}
	seen := make(map[string]bool, len(pinned))
	clean := make([]string, 0, len(pinned))
	for _, key := range pinned {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if !railKeyPattern.MatchString(key) {
			return fmt.Errorf("%w: ungültiger Rail-Schlüssel %q", core.ErrInvalid, key)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		clean = append(clean, key)
	}
	return s.users.SetRailPinned(ctx, id, clean)
}

// SetPerspective stores the user's default studio area
// ('content' | 'admin'); users may set their own, admins any.
func (s *UserService) SetPerspective(ctx context.Context, access core.UserAccess, id int64, perspective string) error {
	if perspective != "content" && perspective != "admin" {
		return fmt.Errorf("%w: unbekannte Perspektive %q", core.ErrInvalid, perspective)
	}
	if access.UserID != id && !access.HasPermission(PermissionUsersManage) {
		return core.ErrForbidden
	}
	return s.users.SetPerspective(ctx, id, perspective)
}

// ResetPassword sets a new password for a user.
func (s *UserService) ResetPassword(ctx context.Context, access core.UserAccess, id int64, password string) error {
	if !access.HasPermission(PermissionUsersManage) {
		return core.ErrForbidden
	}
	target, err := s.users.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if target == nil {
		return core.ErrNotFound
	}
	if target.IsAdmin && !access.IsAdmin {
		return core.ErrForbidden
	}
	if err := DefaultPasswordPolicy.Validate(password, target.Username, target.Email); err != nil {
		if policyErr, ok := err.(*PasswordPolicyError); ok {
			return &ValidationError{Message: policyErr.Message, Fields: map[string][]string{"password": {policyErr.Code}}}
		}
		return err
	}
	passwordHash, err := HashPassword(password)
	if err != nil {
		return err
	}
	return s.users.UpdatePassword(ctx, id, passwordHash)
}

// languageOrDefault fills the studio language of a new user.
func languageOrDefault(language string) string {
	if language == "" {
		return "en"
	}
	return language
}
