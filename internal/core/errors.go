package core

import "errors"

// Sentinel errors returned by services and mapped onto HTTP statuses
// (ARCHITECTURE.md §14).
var (
	ErrNotFound  = errors.New("not found")
	ErrForbidden = errors.New("forbidden")
	ErrConflict  = errors.New("conflict")
	ErrInvalid   = errors.New("invalid")
)
