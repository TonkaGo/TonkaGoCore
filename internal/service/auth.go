package service

import (
	"context"
	"errors"
	"hash/fnv"
	"sync"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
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
	// passwordLoginDisabled turns the password step off globally
	// (TONKAGO_PASSWORD_LOGIN_DISABLED); OIDC/passkey logins still
	// work. Wired after construction from the runtime config.
	passwordLoginDisabled bool
	// loginLocks serializes the read-delay / verify / record-failure
	// sequence per rate-limit key (sharded by hash), so concurrent
	// attempts on one key cannot all pass the delay check before any
	// failure is counted. See serializeLogin.
	loginLocks [256]sync.Mutex
}

func NewAuthService(users UserStore, access AccessStore) *AuthService {
	return &AuthService{users: users, access: access, dummyHash: dummyPasswordHash}
}

// SetPasswordLoginDisabled flips the global password-login switch
// (TONKAGO_PASSWORD_LOGIN_DISABLED).
func (s *AuthService) SetPasswordLoginDisabled(disabled bool) {
	s.passwordLoginDisabled = disabled
}

// ErrPasswordLoginDisabled reports a refused password step (global or
// per-user switch); the message stays generic for the login UI.
var ErrPasswordLoginDisabled = &ValidationError{
	Message: "Password sign-in is disabled. Please sign in with single sign-on or a passkey.",
	Fields:  map[string][]string{"password": {"disabled"}},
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

// serializeLogin locks the shard for a rate-limit key and returns the
// unlock. Holding it across the delay/verify/record sequence makes
// concurrent attempts on the same key run one after another, so they
// cannot all read a low failure count and skip the growing delay
// before the first failure is recorded. Sharded by hash to bound
// memory; two unrelated keys that share a shard only serialize each
// other, which is harmless.
func (s *AuthService) serializeLogin(key string) func() {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	m := &s.loginLocks[h.Sum32()%uint32(len(s.loginLocks))]
	m.Lock()
	return m.Unlock
}

// waitRateDelay sleeps out the largest growing delay among the
// keys (no-op without a limiter); the attempt then proceeds
// normally instead of being refused.
func (s *AuthService) waitRateDelay(ctx context.Context, keys []string) error {
	if s.rateLimiter == nil {
		return nil
	}
	var delay time.Duration
	for _, key := range keys {
		keyDelay, err := s.rateLimiter.DelayFor(ctx, key)
		if err != nil {
			return err
		}
		if keyDelay > delay {
			delay = keyDelay
		}
	}
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Login verifies credentials without a client-IP rate-limit key
// (internal callers/tests); LoginWithSource is the handler entry
// point that also bounds attempts per source address.
func (s *AuthService) Login(ctx context.Context, username, password string) (core.User, error) {
	return s.LoginWithSource(ctx, "", username, password)
}

// LoginWithSource verifies credentials, rejects inactive users, and
// records the login. Repeated failures grow a pre-attempt delay on
// the per-username key and, when clientIP is known, also the
// per-source key (rate limiter, optional) — never a hard lock, so
// failed attempts by a third party (or all users behind one proxy
// IP) cannot lock a legitimate user out; their correct password
// still succeeds after the wait.
func (s *AuthService) LoginWithSource(ctx context.Context, clientIP, username, password string) (core.User, error) {
	keys := []string{"user:" + username}
	if clientIP != "" {
		keys = append(keys, "ip:"+clientIP)
	}
	// Serialize concurrent attempts on the same username key: without
	// this, many parallel logins read the same low failure count and
	// all skip the growing delay before the first failure is recorded.
	unlock := s.serializeLogin(keys[0])
	defer unlock()
	if err := s.waitRateDelay(ctx, keys); err != nil {
		return core.User{}, err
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
			for _, key := range keys {
				if _, limiterErr := s.rateLimiter.RecordFailure(ctx, key); limiterErr != nil {
					return core.User{}, limiterErr
				}
			}
		}
		return core.User{}, ErrInvalidCredentials
	}
	if !user.Active {
		// Burn the same verify time as wrong passwords so account state
		// stays invisible to timing analysis.
		_, _ = VerifyPassword(password, s.dummyHash)
		// Count the attempt like a wrong password: guessing against a
		// deactivated account must be throttled too.
		if s.rateLimiter != nil {
			for _, key := range keys {
				if _, limiterErr := s.rateLimiter.RecordFailure(ctx, key); limiterErr != nil {
					return core.User{}, limiterErr
				}
			}
		}
		return core.User{}, ErrInactiveUser
	}
	if s.passwordLoginDisabled || user.PasswordLoginDisabled {
		// Generic error + recorded failure: the disabled state must
		// stay invisible to unauthenticated probing (the SSO hint is
		// shown from login-options, not from a distinct error here).
		_, _ = VerifyPassword(password, s.dummyHash)
		if s.rateLimiter != nil {
			for _, key := range keys {
				_, _ = s.rateLimiter.RecordFailure(ctx, key)
			}
		}
		return core.User{}, ErrInvalidCredentials
	}
	valid, err := VerifyPassword(password, user.PasswordHash)
	if err != nil {
		return core.User{}, err
	}
	if !valid {
		if s.rateLimiter != nil {
			for _, key := range keys {
				if _, limiterErr := s.rateLimiter.RecordFailure(ctx, key); limiterErr != nil {
					return core.User{}, limiterErr
				}
			}
		}
		return core.User{}, ErrInvalidCredentials
	}
	if s.rateLimiter != nil {
		// Only the account's own counter is reset: a success on one
		// account must not clear the failures a source address piled
		// up against other accounts (the ip key decays on its own).
		s.rateLimiter.Clear(ctx, keys[0])
	}
	if err := s.users.RecordLogin(ctx, user.ID); err != nil {
		return core.User{}, err
	}
	return *user, nil
}

// CreateUser creates a user with a hashed password.
func (s *AuthService) CreateUser(ctx context.Context, username, email, password, displayName string, isAdmin bool) (core.User, error) {
	if err := DefaultPasswordPolicy.Validate(password, username, email); err != nil {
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
	if err := DefaultPasswordPolicy.Validate(newPassword, user.Username, user.Email); err != nil {
		return err
	}
	passwordHash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	return s.users.UpdatePassword(ctx, user.ID, passwordHash)
}

func (s *AuthService) ChangeOwnPassword(ctx context.Context, userID int64, currentPassword, newPassword string) error {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil || !user.Active {
		return ErrInvalidCredentials
	}
	key := "user:" + user.Username
	if err := s.waitRateDelay(ctx, []string{key}); err != nil {
		return err
	}
	if err := DefaultPasswordPolicy.Validate(newPassword, user.Username, user.Email); err != nil {
		var policyErr *PasswordPolicyError
		if errors.As(err, &policyErr) {
			return &ValidationError{Message: policyErr.Message, Fields: map[string][]string{"password": {policyErr.Code}}}
		}
		return err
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

// ConfirmOwnPassword re-checks the signed-in user's password for a
// step-up confirmation (security changes after the recent-login
// window). Same rate limiting as the login; accounts without password
// login (SSO/passkey only) cannot confirm this way.
func (s *AuthService) ConfirmOwnPassword(ctx context.Context, userID int64, password string) error {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil || !user.Active {
		return ErrInvalidCredentials
	}
	key := "user:" + user.Username
	if err := s.waitRateDelay(ctx, []string{key}); err != nil {
		return err
	}
	if s.passwordLoginDisabled || user.PasswordLoginDisabled {
		_, _ = VerifyPassword(password, s.dummyHash)
		return ErrInvalidCredentials
	}
	valid, err := VerifyPassword(password, user.PasswordHash)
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
	if s.rateLimiter != nil {
		s.rateLimiter.Clear(ctx, key)
	}
	return nil
}

// FindUserByUsername looks up a user by username (returns nil when
// unknown); used by the passkey login begin step.
func (s *AuthService) FindUserByUsername(ctx context.Context, username string) (*core.User, error) {
	return s.users.FindByUsername(ctx, username)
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
