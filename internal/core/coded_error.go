package core

import "errors"

// CodedError carries a stable machine-readable code plus an HTTP
// status alongside the human-readable detail message. Service code
// returns it for user-facing failures whose category the API layer
// must preserve (the studio localizes by code); incidental wrapped
// errors keep flowing through the sentinel mapping in the admin
// layer. The detail message stays the fallback text for locales
// without a catalog entry.
type CodedError struct {
	Code    string
	Status  int
	Message string
	// Sentinel is the category error (for example ErrConflict) the coded
	// error belongs to, so errors.Is keeps working for callers.
	Sentinel error
}

func (e *CodedError) Error() string { return e.Message }

// Unwrap exposes the category sentinel, if any.
func (e *CodedError) Unwrap() error { return e.Sentinel }

// NewCodedConflict builds a 409 CodedError that is also ErrConflict.
func NewCodedConflict(code, message string) error {
	return &CodedError{Code: code, Status: 409, Message: message, Sentinel: ErrConflict}
}

// NewCodedError builds a CodedError.
func NewCodedError(status int, code, message string) error {
	return &CodedError{Code: code, Status: status, Message: message}
}

// CodeOf extracts code and status from a CodedError in err's chain;
// ok is false when err carries no code.
func CodeOf(err error) (code string, status int, ok bool) {
	var coded *CodedError
	if errors.As(err, &coded) {
		return coded.Code, coded.Status, true
	}
	return "", 0, false
}
