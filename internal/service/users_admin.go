package service

import (
	"context"

	"github.com/patina-cms/patina/internal/core"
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
	if len(password) < 8 {
		return core.User{}, &ValidationError{
			Message: "Das Passwort muss mindestens 8 Zeichen haben.",
			Fields:  map[string][]string{"password": {"too_short"}},
		}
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

// ResetPassword sets a new password for a user.
func (s *UserService) ResetPassword(ctx context.Context, access core.UserAccess, id int64, password string) error {
	if !access.HasPermission(PermissionUsersManage) {
		return core.ErrForbidden
	}
	if len(password) < 8 {
		return &ValidationError{
			Message: "Das Passwort muss mindestens 8 Zeichen haben.",
			Fields:  map[string][]string{"password": {"too_short"}},
		}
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
		return "de"
	}
	return language
}
