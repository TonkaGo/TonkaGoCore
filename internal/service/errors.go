package service

import "errors"

// Errors raised by application services. InvalidCredentials is
// intentionally not more specific (ARCHITECTURE.md §13).
var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInactiveUser       = errors.New("user is inactive")
)

// PasswordError reports password hashing or verification failure.
type PasswordError struct {
	Message string
}

func (e PasswordError) Error() string {
	return "password error: " + e.Message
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

// SessionError reports session handling failure.
type SessionError struct {
	Message string
}

func (e SessionError) Error() string {
	return "session error: " + e.Message
}

// RenderError reports template rendering failure.
type RenderError struct {
	Message string
}

func (e RenderError) Error() string {
	return "render error: " + e.Message
}
