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
	ChangeOwnPassword(ctx context.Context, id int64, oldHash, newHash string) error
	RecordLogin(ctx context.Context, id int64) error
	// PasswordHash reads the stored PHC hash (session stamp).
	PasswordHash(ctx context.Context, id int64) (string, error)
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
	// rateLimiter locks keys after repeated failures (optional, wired
	// after construction).
	rateLimiter *LoginRateLimiter
}

func NewAuthService(users UserStore, access AccessStore) *AuthService {
	return &AuthService{users: users, access: access, dummyHash: dummyPasswordHash}
}

// SetRateLimiter wires the login rate limiter (optional).
func (s *AuthService) SetRateLimiter(limiter *LoginRateLimiter) {
	s.rateLimiter = limiter
}

// PasswordHashOf reads the current password hash of a user (session
// stamp check; the hash never leaves the server).
func (s *AuthService) PasswordHashOf(ctx context.Context, userID int64) (string, error) {
	return s.users.PasswordHash(ctx, userID)
}

// DeleteExpiredLoginAttempts removes stale rate-limit rows (cleanup
// job); a no-op without a limiter.
func (s *AuthService) DeleteExpiredLoginAttempts(ctx context.Context) (int64, error) {
	if s.rateLimiter == nil {
		return 0, nil
	}
	return s.rateLimiter.DeleteExpired(ctx)
}

// Login verifies credentials, rejects inactive users, and records the
// login. Repeated failures lock the key (rate limiter, optional).
func (s *AuthService) Login(ctx context.Context, username, password string) (core.User, error) {
	if s.rateLimiter != nil {
		locked, until, err := s.rateLimiter.Locked(ctx, "user:"+username)
		if err != nil {
			return core.User{}, err
		}
		if locked {
			return core.User{}, ErrRateLocked(until)
		}
	}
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
		if s.rateLimiter != nil {
			if _, limiterErr := s.rateLimiter.RecordFailure(ctx, "user:"+username); limiterErr != nil {
				return core.User{}, limiterErr
			}
		}
		return core.User{}, ErrInvalidCredentials
	}
	if !user.Active {
		// Burn the same verify time as wrong passwords so account state
		// stays invisible to timing analysis.
		_, _ = VerifyPassword(password, s.dummyHash)
		return core.User{}, ErrInactiveUser
	}
	valid, err := VerifyPassword(password, user.PasswordHash)
	if err != nil {
		return core.User{}, err
	}
	if !valid {
		if s.rateLimiter != nil {
			if _, limiterErr := s.rateLimiter.RecordFailure(ctx, "user:"+username); limiterErr != nil {
				return core.User{}, limiterErr
			}
		}
		return core.User{}, ErrInvalidCredentials
	}
	if s.rateLimiter != nil {
		s.rateLimiter.Clear(ctx, "user:"+username)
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
		Language:     languageOrDefault(""),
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

func (s *AuthService) ChangeOwnPassword(ctx context.Context, userID int64, currentPassword, newPassword string) error {
	if len(newPassword) < 8 {
		return &ValidationError{Message: "Das Passwort muss mindestens 8 Zeichen haben.", Fields: map[string][]string{"password": {"too_short"}}}
	}
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil || !user.Active {
		return ErrInvalidCredentials
	}
	key := "user:" + user.Username
	if s.rateLimiter != nil {
		locked, until, err := s.rateLimiter.Locked(ctx, key)
		if err != nil {
			return err
		}
		if locked {
			return ErrRateLocked(until)
		}
	}
	valid, err := VerifyPassword(currentPassword, user.PasswordHash)
	if err != nil {
		return err
	}
	if !valid {
		if s.rateLimiter != nil {
			if _, err := s.rateLimiter.RecordFailure(ctx, key); err != nil {
				return err
			}
		}
		return ErrInvalidCredentials
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	if err := s.users.ChangeOwnPassword(ctx, userID, user.PasswordHash, hash); err != nil {
		return err
	}
	if s.rateLimiter != nil {
		s.rateLimiter.Clear(ctx, key)
	}
	return nil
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
