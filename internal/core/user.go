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
	LastLoginAt  *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// NewUser holds the fields required to create a user.
type NewUser struct {
	Username     string
	Email        string
	PasswordHash string
	DisplayName  string
	IsAdmin      bool
}
