package core

import (
	"encoding/json"
	"time"
)

// User is a user row as used by services and handlers.
type User struct {
	ID           int64
	Username     string
	Email        string
	PasswordHash string
	DisplayName  string
	Language     string
	IsAdmin      bool
	Active       bool
	// Perspective is the studio area the user lands in
	// ('content' | 'admin'); admins may switch freely.
	Perspective string
	// RailPinned lists the studio rail keys (admin functions and
	// plugin/module entries) this user pinned to the left icon rail,
	// in display order. Visibility still follows the user's rights.
	RailPinned []string
	// TwoFAEmailEnabled opts the user into the email-code second
	// factor at password login.
	TwoFAEmailEnabled bool
	// PasswordLoginDisabled turns the password step off (SSO-only
	// accounts and operator lockdown); OIDC and passkey login stay
	// available.
	PasswordLoginDisabled bool
	LastLoginAt           *time.Time
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

// RailPinnedJSON renders the pinned rail keys for storage (empty
// list stays a valid JSON array).
func RailPinnedJSON(keys []string) json.RawMessage {
	if keys == nil {
		keys = []string{}
	}
	data, err := json.Marshal(keys)
	if err != nil {
		return json.RawMessage("[]")
	}
	return data
}

// NewUser holds the fields required to create a user.
type NewUser struct {
	Username     string
	Email        string
	PasswordHash string
	DisplayName  string
	Language     string
	IsAdmin      bool
}

// Language is a configured CMS language (languages table, §5.2).
type Language struct {
	Code      string
	Name      string
	IsDefault bool
	Active    bool
	// Fallbacks is the ordered display-fallback chain (§5.2): missing
	// localized values or translation texts render from these
	// languages; stored values stay untouched.
	Fallbacks []string
	// IsMandatory marks a language whose required localized fields must
	// be filled on save and restore.
	IsMandatory bool
}
