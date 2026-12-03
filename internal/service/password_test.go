package service

import (
	"strings"
	"testing"
)

func TestHashAndVerifyRoundtrip(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("hashing works: %v", err)
	}
	valid, err := VerifyPassword("correct horse battery staple", hash)
	if err != nil {
		t.Fatalf("verify works: %v", err)
	}
	if !valid {
		t.Fatal("correct password must verify")
	}
	valid, err = VerifyPassword("wrong password", hash)
	if err != nil {
		t.Fatalf("verify works: %v", err)
	}
	if valid {
		t.Fatal("wrong password must not verify")
	}
}

func TestHashesAreSalted(t *testing.T) {
	first, err := HashPassword("same-password")
	if err != nil {
		t.Fatalf("hashing works: %v", err)
	}
	second, err := HashPassword("same-password")
	if err != nil {
		t.Fatalf("hashing works: %v", err)
	}
	if first == second {
		t.Fatal("two hashes of the same password must differ")
	}
}

func TestMalformedHashIsAnError(t *testing.T) {
	if _, err := VerifyPassword("password", "not-a-phc-hash"); err == nil {
		t.Fatal("malformed hash must be an error")
	}
}

func TestHashUsesRustDefaultParameters(t *testing.T) {
	hash, err := HashPassword("params")
	if err != nil {
		t.Fatalf("hashing works: %v", err)
	}
	// Argon2::default() writes $argon2id$v=19$m=19456,t=2,p=1 with a
	// 16-byte salt and a 32-byte key (PHC base64: 22 and 43 characters).
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected PHC parameters: %s", hash)
	}
	segments := strings.Split(hash, "$")
	if len(segments) != 6 {
		t.Fatalf("unexpected segment count: %d", len(segments))
	}
	if got := len(segments[4]); got != 22 {
		t.Fatalf("salt length = %d, want 22", got)
	}
	if got := len(segments[5]); got != 43 {
		t.Fatalf("hash length = %d, want 43", got)
	}
}

func TestVerifyRejectsUnsupportedAlgorithmsAndVersions(t *testing.T) {
	hash, err := HashPassword("params")
	if err != nil {
		t.Fatalf("hashing works: %v", err)
	}
	otherVersion := strings.Replace(hash, "v=19", "v=16", 1)
	if _, err := VerifyPassword("params", otherVersion); err == nil {
		t.Fatal("unsupported version must be an error")
	}
	otherAlgorithm := strings.Replace(hash, "$argon2id$", "$argon2i$", 1)
	if _, err := VerifyPassword("params", otherAlgorithm); err == nil {
		t.Fatal("algorithm mismatch must be an error")
	}
	valid, err := VerifyPassword("wrong password", dummyPasswordHash)
	if err != nil || valid {
		t.Fatalf("dummy hash must verify without error and reject the password: %v", err)
	}
	valid, err = VerifyPassword("patina-timing-pad-v1", dummyPasswordHash)
	if err != nil || !valid {
		t.Fatalf("dummy hash must verify against its password: %v", err)
	}
}
