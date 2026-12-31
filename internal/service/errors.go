package service

import (
	"errors"
	"time"
)

// Errors raised by application services. InvalidCredentials is
// intentionally not more specific (ARCHITECTURE.md §13).
var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInactiveUser       = errors.New("user is inactive")
)

// RateLockedError reports a temporarily locked login key; the generic
// message does not reveal whether the username exists.
type RateLockedError struct {
	Until time.Time
}

func (e *RateLockedError) Error() string {
	return "too many failed attempts — temporarily locked"
}

// ConfigError reports missing or invalid configuration.
type ConfigError struct {
	Message string
}

func (e ConfigError) Error() string {
	return "invalid configuration: " + e.Message
}

// ValidationError reports input validation failures with field codes;
// handlers map it onto 400 with the fields in the error envelope.
type ValidationError struct {
	Message string
	Fields  map[string][]string
}

func (e *ValidationError) Error() string {
	return e.Message
}
