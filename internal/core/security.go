package core

import "time"

// AuthIdentity links a user to an external OIDC subject. The
// (provider, subject) pair is the stable key; email is display data.
type AuthIdentity struct {
	ID        int64
	UserID    int64
	Provider  string
	Subject   string
	Email     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Passkey is one registered WebAuthn credential of a user.
type Passkey struct {
	ID             []byte
	UserID         int64
	PublicKey      []byte
	SignCount      uint64
	BackupEligible *bool
	Name           string
	Transports     []string
	CreatedAt      time.Time
	LastUsedAt     *time.Time
}

// Login challenge kinds (second factor between the first step and
// session issuance).
const (
	ChallengeEmailOTP = "email_otp"
	ChallengeWebAuthn = "webauthn"
)

// LoginChallenge is short-lived second-factor state. Payload holds a
// hash (email OTP) or serialized WebAuthn session data; it never
// holds a usable secret.
type LoginChallenge struct {
	ID        int64
	UserID    int64
	Kind      string
	Payload   string
	Attempts  int
	ExpiresAt time.Time
	CreatedAt time.Time
}
