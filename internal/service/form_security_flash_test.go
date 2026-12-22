package service_test

import (
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

const testSecret = "0123456789012345678901234567890123456789012345678901234567890123456"

func TestFlashRoundTrip(t *testing.T) {
	security, err := service.NewFormSecurity(testSecret)
	if err != nil {
		t.Fatalf("form security: %v", err)
	}
	now := time.Now()
	value, err := security.SignFlash("Danke für Ihre Einsendung!", now)
	if err != nil {
		t.Fatalf("sign flash: %v", err)
	}
	message, ok := security.VerifyFlash(value, now.Add(time.Minute))
	if !ok || message != "Danke für Ihre Einsendung!" {
		t.Fatalf("verify = %q, %v", message, ok)
	}
	// The cookie expires after the lifetime.
	if _, ok := security.VerifyFlash(value, now.Add(31*time.Minute)); ok {
		t.Fatalf("expired flash accepted")
	}
	// Tampered payloads and foreign signatures are rejected.
	if _, ok := security.VerifyFlash(value+"x", now.Add(time.Minute)); ok {
		t.Fatalf("tampered flash accepted")
	}
	other, err := service.NewFormSecurity(testSecret + "6789")
	if err != nil {
		t.Fatalf("other security: %v", err)
	}
	if _, ok := other.VerifyFlash(value, now.Add(time.Minute)); ok {
		t.Fatalf("foreign secret accepted")
	}
	// Empty and oversized messages are rejected at sign time.
	if _, err := security.SignFlash("", now); err == nil {
		t.Fatalf("empty flash accepted")
	}
	if _, err := security.SignFlash(string(make([]rune, 501)), now); err == nil {
		t.Fatalf("oversized flash accepted")
	}
}
