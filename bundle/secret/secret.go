// Package secret protects individual bundle credentials stored in a database.
// Supply a stable, independent 32-byte key from the deployment secret store.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"strings"
)

const prefix = "enc:v1:"

var (
	ErrKey  = errors.New("secret: a 32-byte key is required")
	ErrOpen = errors.New("secret: cannot open stored credential")
)

// IsSealed recognizes the envelope marker, not the authenticity of the data.
func IsSealed(value string) bool { return strings.HasPrefix(value, prefix) }

func codec(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, ErrKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// Seal returns a versioned envelope. Empty fields represent absent credentials.
func Seal(key []byte, value string) (string, error) {
	if value == "" {
		return "", nil
	}
	gcm, err := codec(key)
	if err != nil {
		return "", err
	}
	data := gcm.Seal(nil, nil, []byte(value), nil)
	return prefix + base64.StdEncoding.EncodeToString(data), nil
}

// Open authenticates a non-empty envelope. It never falls back to plaintext.
func Open(key []byte, value string) (string, error) {
	if value == "" {
		return "", nil
	}
	gcm, err := codec(key)
	if err != nil {
		return "", err
	}
	data, ok := strings.CutPrefix(value, prefix)
	if !ok {
		return "", ErrOpen
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return "", ErrOpen
	}
	plain, err := gcm.Open(nil, nil, raw, nil)
	if err != nil {
		return "", ErrOpen
	}
	return string(plain), nil
}
