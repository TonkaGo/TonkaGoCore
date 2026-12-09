package core

import "time"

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
	LastLoginAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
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
