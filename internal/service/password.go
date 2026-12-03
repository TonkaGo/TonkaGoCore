package service

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Password hashing parameters, mirroring Rust's Argon2::default():
// Argon2id, m=19456 KiB, t=2, p=1, PHC string format.
const (
	phcAlgorithm   = "argon2id"
	phcVersion     = 0x13
	phcSaltLength  = 16
	phcKeyLength   = 32
	phcMemory      = 19456
	phcTime        = 2
	phcParallelism = 1
)

// phcBase64 is the PHC crypt-style base64 (std alphabet, no padding).
var phcBase64 = base64.RawStdEncoding

// dummyPasswordHash is a real Argon2id hash of the string
// "patina-timing-pad-v1"; it is verified when a username is unknown so the
// response time matches a wrong password (ARCHITECTURE.md §13). It is not a
// secret.
const dummyPasswordHash = "$argon2id$v=19$m=19456,t=2,p=1$CKiVyELUMRb1B4MQlX2q3w$rolKfVZdAYI7vWTnJI6wiBs+zLop/YStoRioGQMvsdU"

// HashPassword hashes a password with Argon2id and a fresh random salt,
// producing a PHC string like
// $argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>.
func HashPassword(password string) (string, error) {
	salt := make([]byte, phcSaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, phcTime, phcMemory, phcParallelism, phcKeyLength)
	return fmt.Sprintf("$%s$v=%d$m=%d,t=%d,p=%d$%s$%s",
		phcAlgorithm, phcVersion, phcMemory, phcTime, phcParallelism,
		phcBase64.EncodeToString(salt), phcBase64.EncodeToString(key),
	), nil
}

// VerifyPassword checks a password against a stored PHC string. The
// parameters are read from the stored hash, so older hashes keep working.
// It returns false on a mismatch and an error only if the stored hash is
// malformed or incompatible.
func VerifyPassword(password, storedHash string) (bool, error) {
	params, err := parsePHC(storedHash)
	if err != nil {
		return false, err
	}
	key := argon2.IDKey([]byte(password), params.salt, params.time, params.memory, uint8(params.parallelism), uint32(len(params.key)))
	return subtle.ConstantTimeCompare(key, params.key) == 1, nil
}

type phcParams struct {
	salt        []byte
	key         []byte
	version     uint32
	memory      uint32
	time        uint32
	parallelism uint32
}

// parsePHC parses a PHC-formatted Argon2 hash. Deviations from the Rust
// verifier, forced by golang.org/x/crypto/argon2 (which implements only
// Argon2id v=19): a missing or different version, or a non-argon2id
// algorithm, is a malformed-hash error instead of a re-computation.
func parsePHC(encoded string) (phcParams, error) {
	var params phcParams
	parts := strings.Split(encoded, "$")
	if len(parts) < 2 || parts[0] != "" {
		return params, fmt.Errorf("malformed PHC string")
	}
	if parts[1] != phcAlgorithm {
		return params, fmt.Errorf("algorithm mismatch: %s", parts[1])
	}

	var saltEncoded, keyEncoded string
	seenSalt := false
	for _, part := range parts[2:] {
		if part == "" {
			continue
		}
		if !strings.Contains(part, "=") {
			if !seenSalt {
				saltEncoded = part
				seenSalt = true
			} else {
				keyEncoded = part
			}
			continue
		}
		for _, assignment := range strings.Split(part, ",") {
			name, value, found := strings.Cut(assignment, "=")
			if !found {
				return params, fmt.Errorf("malformed PHC parameter: %s", assignment)
			}
			number, err := strconv.ParseUint(value, 10, 32)
			if err != nil {
				return params, fmt.Errorf("malformed PHC parameter: %s", assignment)
			}
			switch name {
			case "v":
				params.version = uint32(number)
			case "m":
				params.memory = uint32(number)
			case "t":
				params.time = uint32(number)
			case "p":
				params.parallelism = uint32(number)
			default:
				return params, fmt.Errorf("unknown PHC parameter: %s", name)
			}
		}
	}

	if params.version != phcVersion {
		return params, fmt.Errorf("unsupported argon2 version: %d", params.version)
	}
	if params.time == 0 || params.parallelism == 0 || params.parallelism > 255 || params.memory < 8*params.parallelism {
		return params, fmt.Errorf("invalid argon2 parameters")
	}
	if saltEncoded == "" || keyEncoded == "" {
		return params, fmt.Errorf("malformed PHC string")
	}
	salt, err := phcBase64.DecodeString(saltEncoded)
	if err != nil || len(salt) == 0 {
		return params, fmt.Errorf("malformed PHC salt")
	}
	key, err := phcBase64.DecodeString(keyEncoded)
	if err != nil || len(key) < 4 {
		return params, fmt.Errorf("malformed PHC hash")
	}
	params.salt = salt
	params.key = key
	return params, nil
}
