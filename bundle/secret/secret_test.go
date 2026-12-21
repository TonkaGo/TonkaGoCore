package secret

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestEnvelope(t *testing.T) {
	key := bytes.Repeat([]byte{3}, 32)
	const value = "fixture-secret"
	a, err := Seal(key, value)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Seal(key, value)
	if err != nil || a == b || !IsSealed(a) || strings.Contains(a, value) {
		t.Fatal("invalid envelopes")
	}
	if _, err := Seal(nil, value); !errors.Is(err, ErrKey) {
		t.Fatal(err)
	}
	if _, err := Open(bytes.Repeat([]byte{4}, 32), a); !errors.Is(err, ErrOpen) {
		t.Fatal(err)
	}
	for _, bad := range []string{value, "enc:v1:AA==", "enc:v1:!", "enc:v2:abc", a[:len(a)-4]} {
		if got, err := Open(key, bad); err == nil || got != "" {
			t.Fatal("accepted invalid envelope")
		}
	}
	// The old AI format contains nonce || ciphertext || tag.
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, legacy.NonceSize())
	old := "enc:v1:" + base64.StdEncoding.EncodeToString(legacy.Seal(nonce, nonce, []byte(value), nil))
	if got, err := Open(key, old); err != nil || got != value {
		t.Fatal("cannot read legacy envelope", err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(a, "enc:v1:"))
	if err != nil {
		t.Fatal(err)
	}
	n := legacy.NonceSize()
	if got, err := legacy.Open(nil, raw[:n], raw[n:], nil); err != nil || string(got) != value {
		t.Fatal("legacy reader cannot read new envelope", err)
	}
}
