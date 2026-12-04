package service

import (
	"context"

	"github.com/tonkago/tonkago/internal/core"
)

// UserStore is the persistence the auth service needs; internal/store
// implements it.
type UserStore interface {
	Create(ctx context.Context, user core.NewUser) (core.User, error)
	FindByID(ctx context.Context, id int64) (*core.User, error)
	FindByUsername(ctx context.Context, username string) (*core.User, error)
	UpdatePassword(ctx context.Context, id int64, passwordHash string) error
	RecordLogin(ctx context.Context, id int64) error
}

// AccessStore loads the authorization data a user needs.
type AccessStore interface {
	Load(ctx context.Context, userID int64) (core.UserAccess, error)
}

// AuthService provides authentication and user management.
type AuthService struct {
	users  UserStore
	access AccessStore
	// dummyHash keeps the timing of an unknown-username attempt close to
	// the timing of a real verification (ARCHITECTURE.md §13).
	dummyHash string
}

func NewAuthService(users UserStore, access AccessStore) *AuthService {
	return &AuthService{users: users, access: access, dummyHash: dummyPasswordHash}
}

// Login verifies credentials, rejects inactive users, and records the
// login.
func (s *AuthService) Login(ctx context.Context, username, password string) (core.User, error) {
	user, err := s.users.FindByUsername(ctx, username)
	if err != nil {
		return core.User{}, err
	}
	if user == nil {
		// Compare against a dummy hash so unknown usernames take a similar
		// time as wrong passwords.
		if _, err := VerifyPassword(password, s.dummyHash); err != nil {
			return core.User{}, err
		}
		return core.User{}, ErrInvalidCredentials
	}
	if !user.Active {
		return core.User{}, ErrInactiveUser
	}
	valid, err := VerifyPassword(password, user.PasswordHash)
	if err != nil {
		return core.User{}, err
	}
	if !valid {
		return core.User{}, ErrInvalidCredentials
	}
	if err := s.users.RecordLogin(ctx, user.ID); err != nil {
		return core.User{}, err
	}
	return *user, nil
}

// CreateUser creates a user with a hashed password.
func (s *AuthService) CreateUser(ctx context.Context, username, email, password, displayName string, isAdmin bool) (core.User, error) {
	passwordHash, err := HashPassword(password)
	if err != nil {
		return core.User{}, err
	}
	return s.users.Create(ctx, core.NewUser{
		Username:     username,
		Email:        email,
		PasswordHash: passwordHash,
		DisplayName:  displayName,
		IsAdmin:      isAdmin,
	})
}

// ResetPassword sets a new password for an existing user.
func (s *AuthService) ResetPassword(ctx context.Context, username, newPassword string) error {
	user, err := s.users.FindByUsername(ctx, username)
	if err != nil {
		return err
	}
	if user == nil {
		return core.ErrNotFound
	}
	passwordHash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	return s.users.UpdatePassword(ctx, user.ID, passwordHash)
}

// FindUser looks up a user by id.
func (s *AuthService) FindUser(ctx context.Context, id int64) (*core.User, error) {
	return s.users.FindByID(ctx, id)
}

// Access loads global permissions and workspace grants for a user.
func (s *AuthService) Access(ctx context.Context, userID int64) (core.UserAccess, error) {
	access, err := s.access.Load(ctx, userID)
	if err != nil {
		return core.UserAccess{}, err
	}
	// UserID rides along so audit fields (deleted_by etc.) resolve.
	access.UserID = userID
	return access, nil
}
