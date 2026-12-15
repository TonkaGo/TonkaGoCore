package core

import (
	"fmt"
	"testing"
)

func TestCodedErrorRoundTrip(t *testing.T) {
	err := NewCodedError(409, "conflict", "Bereits vorhanden.")
	code, status, ok := CodeOf(err)
	if !ok || code != "conflict" || status != 409 {
		t.Fatalf("CodeOf = %q, %d, %v; want conflict, 409, true", code, status, ok)
	}
	wrapped := fmt.Errorf("objects: %w", err)
	code, status, ok = CodeOf(wrapped)
	if !ok || code != "conflict" || status != 409 {
		t.Fatalf("wrapped CodeOf = %q, %d, %v; want conflict, 409, true", code, status, ok)
	}
	if _, _, ok := CodeOf(fmt.Errorf("plain")); ok {
		t.Fatal("plain error must not carry a code")
	}
}
