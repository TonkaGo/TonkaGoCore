package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// SecurityStore is the persistence the security service needs.
type SecurityStore interface {
	CreateIdentity(ctx context.Context, userID int64, provider, subject, email string) (core.AuthIdentity, error)
	FindIdentity(ctx context.Context, provider, subject string) (*core.AuthIdentity, error)
	ListIdentities(ctx context.Context, userID int64) ([]core.AuthIdentity, error)
	DeleteIdentity(ctx context.Context, userID, id int64) error
	CreatePasskey(ctx context.Context, key core.Passkey) (core.Passkey, error)
	FindPasskey(ctx context.Context, id []byte) (*core.Passkey, error)
	ListPasskeys(ctx context.Context, userID int64) ([]core.Passkey, error)
	UpdatePasskeyUse(ctx context.Context, id []byte, signCount uint64, eligible bool) error
	DeletePasskey(ctx context.Context, userID int64, id []byte) error
	CreateChallenge(ctx context.Context, challenge core.LoginChallenge) (core.LoginChallenge, error)
	LatestChallenge(ctx context.Context, userID int64, kind string) (*core.LoginChallenge, error)
	IncChallengeAttempts(ctx context.Context, id int64) (int64, error)
	DeleteChallenge(ctx context.Context, id int64) error
	ClearChallenges(ctx context.Context, userID int64, kind string) error
	SetTwoFAEmail(ctx context.Context, userID int64, enabled bool) error
	SetPasswordLoginDisabled(ctx context.Context, userID int64, disabled bool) error
}

// UserLookup resolves users for the security flows.
type UserLookup interface {
	FindByID(ctx context.Context, id int64) (*core.User, error)
	FindByUsername(ctx context.Context, username string) (*core.User, error)
	Create(ctx context.Context, user core.NewUser) (core.User, error)
	RecordLogin(ctx context.Context, id int64) error
}

// SecurityService owns second-factor state: email OTP challenges,
// passkey credentials and OIDC identity links. It never issues
// sessions — the admin layer promotes a verified factor into the
// session once the service reports success.
type SecurityService struct {
	store SecurityStore
	users UserLookup
}

// NewSecurityService wires the service.
func NewSecurityService(store SecurityStore, users UserLookup) *SecurityService {
	return &SecurityService{store: store, users: users}
}

// EmailOTP offers the second factor a login currently needs. Methods
// lists what the user may use next (email code and/or passkey); the
// studio renders exactly those buttons.
type EmailOTP struct {
	// ChallengeID is opaque to the client (never required, only for
	// debugging); verification always re-reads the latest challenge.
	ChallengeID int64
}

// SecondFactorMethods reports which second factors a verified first
// factor (password, OIDC, passkey) still requires. An empty result
// means the login may proceed straight to a session.
func (s *SecurityService) SecondFactorMethods(ctx context.Context, user core.User) ([]string, error) {
	methods := []string{}
	if user.TwoFAEmailEnabled {
		methods = append(methods, core.ChallengeEmailOTP)
	}
	keys, err := s.store.ListPasskeys(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if len(keys) > 0 {
		methods = append(methods, core.ChallengeWebAuthn)
	}
	return methods, nil
}

// HasPasskeys reports whether the user owns at least one credential.
func (s *SecurityService) HasPasskeys(ctx context.Context, userID int64) (bool, error) {
	keys, err := s.store.ListPasskeys(ctx, userID)
	return len(keys) > 0, err
}

// --- email OTP ---

const (
	emailOTPBytes    = 5 // 10 hex chars of entropy, displayed grouped
	emailOTPTTL      = 10 * time.Minute
	emailOTPMaxTries = 5
	// emailOTPMinInterval throttles code issuance per account: without
	// it an attacker who knows a password (or just a user id) could mint
	// and mail a fresh code on every request, flooding the mailbox and
	// repeatedly resetting the attempt budget.
	emailOTPMinInterval = 60 * time.Second
)

// ErrEmailOTPThrottled is returned by BeginEmailOTP when a code was
// issued for the account within emailOTPMinInterval. The still-valid
// code stands; the caller must not mail a new one.
var ErrEmailOTPThrottled = errors.New("email code requested too recently")

// BeginEmailOTP creates a fresh challenge and returns the plain code
// exactly once (the caller mails it). Only the SHA-256 hash is kept.
func (s *SecurityService) BeginEmailOTP(ctx context.Context, userID int64) (string, error) {
	// Refuse to re-issue while a recent code is still fresh, so the mail
	// and the attempt budget cannot be reset at will.
	if latest, err := s.store.LatestChallenge(ctx, userID, core.ChallengeEmailOTP); err != nil {
		return "", err
	} else if latest != nil && time.Since(latest.CreatedAt) < emailOTPMinInterval {
		return "", ErrEmailOTPThrottled
	}
	if err := s.store.ClearChallenges(ctx, userID, core.ChallengeEmailOTP); err != nil {
		return "", err
	}
	raw := make([]byte, emailOTPBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate email code: %w", err)
	}
	code := strings.ToUpper(hex.EncodeToString(raw))
	challenge := core.LoginChallenge{
		UserID: userID, Kind: core.ChallengeEmailOTP,
		Payload:   hashOTP(code),
		ExpiresAt: time.Now().Add(emailOTPTTL),
	}
	if _, err := s.store.CreateChallenge(ctx, challenge); err != nil {
		return "", err
	}
	return code, nil
}

// VerifyEmailOTP checks the submitted code against the latest
// challenge. Five wrong attempts burn the challenge; a correct code
// consumes it (single use).
func (s *SecurityService) VerifyEmailOTP(ctx context.Context, userID int64, code string) error {
	challenge, err := s.store.LatestChallenge(ctx, userID, core.ChallengeEmailOTP)
	if err != nil {
		return err
	}
	if challenge == nil {
		return ErrInvalidCredentials
	}
	// Consume one attempt atomically BEFORE comparing: concurrent
	// guesses can then never exceed the attempt budget.
	// An exhausted challenge stays until it expires or is replaced:
	// deleting it would lift the cooldown of BeginEmailOTP.
	_, err = s.store.IncChallengeAttempts(ctx, challenge.ID)
	if err != nil {
		if errors.Is(err, core.ErrNotFound) {
			return ErrInvalidCredentials
		}
		return err
	}
	candidate := hashOTP(strings.ToUpper(strings.TrimSpace(code)))
	if subtle.ConstantTimeCompare([]byte(candidate), []byte(challenge.Payload)) != 1 {
		return ErrInvalidCredentials
	}
	// Consuming the code is the decision: of two parallel requests with
	// the right code only the one that deletes the challenge succeeds.
	if err := s.store.DeleteChallenge(ctx, challenge.ID); err != nil {
		if errors.Is(err, core.ErrNotFound) {
			return ErrInvalidCredentials
		}
		return err
	}
	return nil
}

func hashOTP(code string) string {
	sum := sha256.Sum256([]byte("tonkago-email-otp\x00" + code))
	return hex.EncodeToString(sum[:])
}

// --- preferences ---

// SetEmailTwoFA toggles the email second factor for the caller.
func (s *SecurityService) SetEmailTwoFA(ctx context.Context, userID int64, enabled bool) error {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil || !user.Active {
		return ErrInvalidCredentials
	}
	if enabled && user.Email == "" {
		return &ValidationError{Message: "The email code requires an email address in your profile.", Fields: map[string][]string{"twofa_email": {"email_required"}}}
	}
	if err := s.store.SetTwoFAEmail(ctx, userID, enabled); err != nil {
		return err
	}
	if !enabled {
		return s.store.ClearChallenges(ctx, userID, core.ChallengeEmailOTP)
	}
	return nil
}

// --- passkey registry accessors (ceremonies live in webauthn.go) ---

func (s *SecurityService) ListPasskeys(ctx context.Context, userID int64) ([]core.Passkey, error) {
	return s.store.ListPasskeys(ctx, userID)
}

func (s *SecurityService) DeletePasskey(ctx context.Context, userID int64, id []byte) error {
	return s.store.DeletePasskey(ctx, userID, id)
}

// SetPasswordLoginDisabled flips a user's password-login switch
// (SSO-only accounts, operator lockdown). It is also the JIT default.
func (s *SecurityService) SetPasswordLoginDisabled(ctx context.Context, userID int64, disabled bool) error {
	return s.store.SetPasswordLoginDisabled(ctx, userID, disabled)
}

// EncodePasskeyID renders a credential id for the studio (base64url).
func EncodePasskeyID(id []byte) string {
	return base64.RawURLEncoding.EncodeToString(id)
}

// DecodePasskeyID parses a credential id from the studio.
func DecodePasskeyID(encoded string) ([]byte, error) {
	id, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return nil, &ValidationError{Message: "Invalid passkey ID.", Fields: map[string][]string{"passkey_id": {"invalid"}}}
	}
	return id, nil
}
