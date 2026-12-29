package service

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Password hashing parameters: Argon2id with m=19456 KiB, t=2, p=1, PHC
// string format (compatible with existing TonkaGo password hashes).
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
// "tonkago-timing-pad-v1"; it is verified when a username is unknown so the
// response time matches a wrong password (ARCHITECTURE.md §13). It is not a
// secret.
const dummyPasswordHash = "$argon2id$v=19$m=19456,t=2,p=1$t6/6pqFTFZH5Fv8CmBOaAQ$qG2rqs1tXCrSnT9C+ncNOoIRqUT6Vv9hFLWxu5VPI4I"

// PasswordPolicy configures the minimum strength for new passwords
// (create, reset, change). The zero value accepts the defaults.
type PasswordPolicy struct {
	// MinLength is the minimum password length in characters.
	MinLength int
	// RequireMixedClasses requires at least three of the four classes
	// (lower, upper, digit, symbol).
	RequireMixedClasses bool
	// RequireSymbol makes a non-alphanumeric character mandatory.
	RequireSymbol bool
}

// DefaultPasswordPolicy is the shipped policy: at least 12 characters,
// a symbol is mandatory, at least three of the four character classes,
// no common passwords and no obvious sequences/repetitions. The
// concrete numbers are exposed to the studio via login-options so the
// strength meter never drifts from the server rules.
var DefaultPasswordPolicy = PasswordPolicy{MinLength: 12, RequireMixedClasses: true, RequireSymbol: true}

// PasswordStrength scores a candidate password from 0 (very weak)
// to 4 (strong). It is the single source of truth for both the
// server rejection (score < 2 refuses) and the studio meter.
type PasswordStrength struct {
	Score    int      `json:"score"`
	Length   int      `json:"length"`
	Classes  int      `json:"classes"`
	Problems []string `json:"problems,omitempty"`
}

// MinAcceptableStrength is the lowest score Validate accepts.
const MinAcceptableStrength = 2

// AssessPasswordStrength computes the score and the problem codes
// (too_short, missing_symbol, too_few_classes, too_common,
// too_patterned, resembles_account) independently of the account
// checks in Validate.
func AssessPasswordStrength(password, username, email string) PasswordStrength {
	result := PasswordStrength{Length: utf8.RuneCountInString(password), Classes: characterClasses(password)}
	lowered := strings.ToLower(password)
	if result.Length < DefaultPasswordPolicy.MinLength {
		result.Problems = append(result.Problems, "too_short")
	}
	if !hasSymbol(password) {
		result.Problems = append(result.Problems, "missing_symbol")
	}
	if result.Classes < 3 {
		result.Problems = append(result.Problems, "too_few_classes")
	}
	if isCommonPassword(lowered) {
		result.Problems = append(result.Problems, "too_common")
	}
	if hasObviousPattern(password) {
		result.Problems = append(result.Problems, "too_patterned")
	}
	for _, identifier := range []string{strings.ToLower(username), strings.ToLower(email)} {
		local, _, _ := strings.Cut(identifier, "@")
		if (len(identifier) >= 4 && containsToken(lowered, identifier)) || (len(local) >= 4 && containsToken(lowered, local)) {
			result.Problems = append(result.Problems, "resembles_account")
			break
		}
	}
	score := 0
	if result.Length >= DefaultPasswordPolicy.MinLength {
		score++
	}
	if result.Length >= 16 {
		score++
	}
	if result.Classes >= 3 {
		score++
	}
	if result.Classes == 4 {
		score++
	}
	for _, problem := range result.Problems {
		switch problem {
		case "too_common", "too_patterned", "resembles_account":
			score = 0
		case "too_short":
			if score > 1 {
				score = 1
			}
		case "missing_symbol":
			if score > 2 {
				score = 2
			}
		case "too_few_classes":
			if score > 2 {
				score = 2
			}
		}
	}
	result.Score = score
	return result
}

func hasSymbol(password string) bool {
	for _, r := range password {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return true
		}
	}
	return false
}

// hasObviousPattern detects the guesses a human (or a short wordlist
// rule) tries first: long ascending/descending runs (12345, abcd),
// immediate repetitions (aaaaaa, abcabc) and keyboard walks
// (qwertz). It is deliberately conservative — a strong passphrase
// rarely trips it.
func hasObviousPattern(password string) bool {
	return hasSequentialRun(password, 5) || hasRepeatedRun(password, 4) || hasKeyboardWalk(password)
}

func hasSequentialRun(password string, minLen int) bool {
	runes := []rune(password)
	if len(runes) < minLen {
		return false
	}
	for i := 0; i+minLen-1 < len(runes); i++ {
		step := runes[i+1] - runes[i]
		if step != 1 && step != -1 {
			continue
		}
		ok := true
		for j := 1; j < minLen; j++ {
			if runes[i+j]-runes[i+j-1] != step {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func hasRepeatedRun(password string, minRep int) bool {
	runes := []rune(password)
	// Same character repeated (aaaa…).
	count := 1
	for i := 1; i < len(runes); i++ {
		if runes[i] == runes[i-1] {
			count++
			if count >= minRep {
				return true
			}
		} else {
			count = 1
		}
	}
	// Short unit repeated immediately (abcabc, 121212), at any offset.
	for unit := 2; unit <= 4; unit++ {
		for start := 0; start+3*unit <= len(runes); start++ {
			repeated := true
			for rep := 1; rep < 3 && repeated; rep++ {
				for j := 0; j < unit; j++ {
					if runes[start+rep*unit+j] != runes[start+j] {
						repeated = false
						break
					}
				}
			}
			if repeated {
				return true
			}
		}
	}
	return false
}

var keyboardRows = []string{
	"qwertzuiop", "qwertyuiop", "asdfghjkl", "yxcvbnm", "1234567890",
	"azertyuiop", "qsdfghjklm", "wxcvbn",
}

func hasKeyboardWalk(password string) bool {
	lowered := strings.ToLower(password)
	for _, row := range keyboardRows {
		if strings.Contains(lowered, row[:5]) {
			return true
		}
		// Reverse walks count too (98765, poiuy).
		reversed := reverseRunes(row)
		if strings.Contains(lowered, reversed[:5]) {
			return true
		}
	}
	return false
}

func reverseRunes(value string) string {
	runes := []rune(value)
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	return string(runes)
}

// PasswordPolicyError explains why a candidate password was rejected.
// Fields codes stay stable for the studio (too_short, too_weak,
// too_common, resembles_account).
type PasswordPolicyError struct {
	Message string
	Code    string
}

func (e *PasswordPolicyError) Error() string { return e.Message }

// ValidatePassword checks a candidate password against the policy and
// the account identifiers it must not resemble. It returns nil when
// the password is acceptable.
func (p PasswordPolicy) Validate(password, username, email string) error {
	minLength := p.MinLength
	if minLength <= 0 {
		minLength = DefaultPasswordPolicy.MinLength
	}
	if utf8.RuneCountInString(password) < minLength {
		return &PasswordPolicyError{
			Message: fmt.Sprintf("The password must have at least %d characters.", minLength),
			Code:    "too_short",
		}
	}
	lowered := strings.ToLower(password)
	for _, identifier := range []string{strings.ToLower(username), strings.ToLower(email)} {
		// Short identifiers ("adm", "a@b.de") match almost any strong
		// password by accident; only meaningful ones count, and only
		// as a whole token (not buried inside a longer word).
		if len(identifier) >= 4 && containsToken(lowered, identifier) {
			return &PasswordPolicyError{
				Message: "The password must not contain the username or email.",
				Code:    "resembles_account",
			}
		}
		local, _, _ := strings.Cut(identifier, "@")
		if len(local) >= 4 && containsToken(lowered, local) {
			return &PasswordPolicyError{
				Message: "The password must not contain the username or email.",
				Code:    "resembles_account",
			}
		}
	}
	if hasObviousPattern(password) {
		return &PasswordPolicyError{
			Message: "The password contains an overly obvious sequence or repetition (e.g. 123456 or abcabc).",
			Code:    "too_patterned",
		}
	}
	if isCommonPassword(lowered) {
		return &PasswordPolicyError{
			Message: "This password is too common. Please choose a less usual one.",
			Code:    "too_common",
		}
	}
	requireSymbol := p.RequireSymbol || p.MinLength == 0 && DefaultPasswordPolicy.RequireSymbol
	if requireSymbol && !hasSymbol(password) {
		return &PasswordPolicyError{
			Message: "The password must contain at least one special character (e.g. !, -, _ or ?).",
			Code:    "missing_symbol",
		}
	}
	if p.RequireMixedClasses || p.MinLength == 0 && DefaultPasswordPolicy.RequireMixedClasses {
		if characterClasses(password) < 3 {
			return &PasswordPolicyError{
				Message: "The password must mix at least three kinds of characters (lowercase/uppercase letters, digits, special characters).",
				Code:    "too_weak",
			}
		}
	}
	if AssessPasswordStrength(password, username, email).Score < MinAcceptableStrength {
		return &PasswordPolicyError{
			Message: "The password is too weak. Please choose a longer and more varied one.",
			Code:    "too_weak",
		}
	}
	return nil
}

// containsToken reports whether needle appears in haystack bounded
// by non-letters (or string edges), so "admin" inside "administrator"
// does not count but "admin2026" and "my-admin-pw" do.
func containsToken(haystack, needle string) bool {
	for start := 0; ; {
		idx := strings.Index(haystack[start:], needle)
		if idx < 0 {
			return false
		}
		pos := start + idx
		end := pos + len(needle)
		beforeOK := pos == 0 || !isASCIILetter(haystack[pos-1])
		afterOK := end == len(haystack) || !isASCIILetter(haystack[end])
		if beforeOK && afterOK {
			return true
		}
		start = pos + 1
		if start >= len(haystack) {
			return false
		}
	}
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func characterClasses(password string) int {
	var lower, upper, digit, symbol bool
	for _, r := range password {
		switch {
		case r >= 'a' && r <= 'z':
			lower = true
		case r >= 'A' && r <= 'Z':
			upper = true
		case r >= '0' && r <= '9':
			digit = true
		default:
			symbol = true
		}
	}
	count := 0
	for _, set := range []bool{lower, upper, digit, symbol} {
		if set {
			count++
		}
	}
	return count
}

// isCommonPassword matches a short built-in top-password list plus
// trivially padded variants (password123, admin2024, …). It is a
// speed bump, not a breach corpus; Argon2id and the rate limiter do
// the heavy lifting.
func isCommonPassword(lowered string) bool {
	if _, ok := commonPasswords[lowered]; ok {
		return true
	}
	trimmed := strings.TrimRight(lowered, "0123456789!?.*")
	if _, ok := commonPasswords[trimmed]; ok {
		return true
	}
	return lowered == "tonkago" || lowered == "tonkago123"
}

var commonPasswords = map[string]bool{
	"password": true, "password1": true, "password123": true, "123456": true,
	"12345678": true, "123456789": true, "1234567890": true, "12345": true,
	"qwerty": true, "qwerty123": true, "abc123": true, "111111": true,
	"123123": true, "admin": true, "admin123": true, "administrator": true,
	"letmein": true, "welcome": true, "welcome123": true, "login": true,
	"changeme": true, "default": true, "secret": true, "secret123": true,
	"monkey": true, "dragon": true, "football": true, "baseball": true,
	"iloveyou": true, "princess": true, "sunshine": true, "master": true,
	"hello": true, "freedom": true, "whatever": true, "qazwsx": true,
	"trustno1": true, "starwars": true, "passw0rd": true, "p@ssw0rd": true,
	"passwort": true, "passwort123": true, "geheim": true, "geheimnis": true,
	"admin2024": true, "admin2025": true, "admin2026": true, "password2024": true,
	"password2025": true, "password2026": true, "tonkago": true, "tonkago123": true,
}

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

// parsePHC parses a PHC-formatted Argon2 hash. A missing or different
// version, or a non-argon2id algorithm, is a malformed-hash error (the
// verifier recomputes only Argon2id v=19).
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
