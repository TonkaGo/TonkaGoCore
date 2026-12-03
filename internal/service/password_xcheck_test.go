package service

import (
	"testing"
)

// TestCrossLanguageVector verifies a PHC hash produced by an independent
// implementation (argon2-cffi 25.1, fixed salt) with the Go verifier.
func TestCrossLanguageVector(t *testing.T) {
	vector := "$argon2id$v=19$m=19456,t=2,p=1$MDEyMzQ1Njc4OWFiY2RlZg$qhGYb1MyPEE+aES/CN6NCQDLQrWvmzyI+WAxnX2ZLmI"
	valid, err := VerifyPassword("pw", vector)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !valid {
		t.Fatal("cross-language vector must verify")
	}
	invalid, err := VerifyPassword("wrong", vector)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if invalid {
		t.Fatal("wrong password must not verify")
	}
}
