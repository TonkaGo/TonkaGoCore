package service

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const formTokenLifetime = 2 * time.Hour

const (
	flashLifetime  = 30 * time.Minute
	maxFlashRunes  = 500
	flashSeparator = "."
)

// FormSecurity signs browser-bound form tokens and rate-limit keys.
type FormSecurity struct {
	secret []byte
}

func NewFormSecurity(secret string) (*FormSecurity, error) {
	if len(secret) < 64 {
		return nil, fmt.Errorf("form security requires a session secret of at least 64 characters")
	}
	return &FormSecurity{secret: []byte(secret)}, nil
}

func validFormNonce(nonce string) bool {
	raw, err := hex.DecodeString(nonce)
	return err == nil && len(raw) == 32
}

func (s *FormSecurity) sign(parts ...string) string {
	mac := hmac.New(sha256.New, s.secret)
	for _, part := range parts {
		_, _ = mac.Write([]byte(strconv.Itoa(len(part))))
		_, _ = mac.Write([]byte(":"))
		_, _ = mac.Write([]byte(part))
	}
	return hex.EncodeToString(mac.Sum(nil))
}

// IssueToken reuses a valid browser nonce or creates a fresh one.
func (s *FormSecurity) IssueToken(nonce, host string, documentID int64, now time.Time) (string, string, error) {
	if host == "" || documentID < 1 {
		return "", "", fmt.Errorf("invalid form token scope")
	}
	if !validFormNonce(nonce) {
		random := make([]byte, 32)
		if _, err := rand.Read(random); err != nil {
			return "", "", fmt.Errorf("create form nonce: %w", err)
		}
		nonce = hex.EncodeToString(random)
	}
	timestamp := strconv.FormatInt(now.Unix(), 10)
	signature := s.sign("form-csrf", strings.ToLower(host), strconv.FormatInt(documentID, 10), nonce, timestamp)
	return nonce, timestamp + "." + signature, nil
}

func (s *FormSecurity) VerifyToken(nonce, token, host string, documentID int64, now time.Time) bool {
	if !validFormNonce(nonce) || host == "" || documentID < 1 {
		return false
	}
	timestamp, signature, ok := strings.Cut(token, ".")
	issued, err := strconv.ParseInt(timestamp, 10, 64)
	if !ok || err != nil || len(signature) != sha256.Size*2 {
		return false
	}
	when := time.Unix(issued, 0)
	if when.After(now) || now.Sub(when) > formTokenLifetime {
		return false
	}
	expected := s.sign("form-csrf", strings.ToLower(host), strconv.FormatInt(documentID, 10), nonce, timestamp)
	return hmac.Equal([]byte(signature), []byte(expected))
}

// FormTokenLifetime reports how long a visitor can send a loaded form.
func FormTokenLifetime() time.Duration { return formTokenLifetime }

// SubmissionKey identifies one submission by the form token and its content
// without revealing either.
func (s *FormSecurity) SubmissionKey(parts ...string) string {
	return s.sign(append([]string{"form-submission"}, parts...)...)
}

func (s *FormSecurity) RateKey(address netip.Addr, documentID int64) string {
	return s.sign("form-rate-limit", RateLimitAddress(address), strconv.FormatInt(documentID, 10))
}

// RateLimitAddress is the rate-limit identity of a client address: an
// IPv4 address as is, an IPv6 address by its /64 network — one client
// usually holds a whole /64 and could rotate through it otherwise.
func RateLimitAddress(address netip.Addr) string {
	address = address.Unmap()
	if address.Is6() {
		if prefix, err := address.Prefix(64); err == nil {
			return prefix.String()
		}
	}
	return address.String()
}

// FlashLifetime reports how long a flash cookie stays valid (cookie
// MaxAge uses the same duration).
func FlashLifetime() time.Duration { return flashLifetime }

// SignFlash turns a short one-shot success message into a signed,
// expiring cookie value (the form equivalent of flash
// messages).
func (s *FormSecurity) SignFlash(message string, now time.Time) (string, error) {
	runes := []rune(message)
	if len(runes) == 0 || len(runes) > maxFlashRunes {
		return "", fmt.Errorf("invalid flash message length")
	}
	if strings.ContainsAny(message, "\x00\r\n") {
		return "", fmt.Errorf("invalid flash message")
	}
	payload := base64.RawURLEncoding.EncodeToString([]byte(message))
	timestamp := strconv.FormatInt(now.Unix(), 10)
	signature := s.sign("form-flash", timestamp, payload)
	return timestamp + flashSeparator + payload + flashSeparator + signature, nil
}

// VerifyFlash validates a flash cookie value and returns the message.
// The cookie is one-shot: the reader clears it afterwards.
func (s *FormSecurity) VerifyFlash(value string, now time.Time) (string, bool) {
	timestamp, rest, ok := strings.Cut(value, flashSeparator)
	if !ok {
		return "", false
	}
	payload, signature, ok := strings.Cut(rest, flashSeparator)
	if !ok {
		return "", false
	}
	issued, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || len(signature) != sha256.Size*2 {
		return "", false
	}
	when := time.Unix(issued, 0)
	if when.After(now) || now.Sub(when) > flashLifetime {
		return "", false
	}
	expected := s.sign("form-flash", timestamp, payload)
	if !hmac.Equal([]byte(signature), []byte(expected)) {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return "", false
	}
	message := string(raw)
	if message == "" || len([]rune(message)) > maxFlashRunes {
		return "", false
	}
	return message, true
}

// FormClientIP trusts X-Forwarded-For only through explicitly trusted peers.
func FormClientIP(remote string, forwarded []string, trusted []netip.Prefix) (netip.Addr, error) {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("invalid remote address: %w", err)
	}
	current, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("invalid remote IP: %w", err)
	}
	current = current.Unmap()
	isTrusted := func(address netip.Addr) bool {
		for _, prefix := range trusted {
			if prefix.Contains(address) {
				return true
			}
		}
		return false
	}
	if !isTrusted(current) || len(forwarded) == 0 {
		return current, nil
	}
	parts := strings.Split(strings.Join(forwarded, ","), ",")
	if len(parts) > 32 {
		return netip.Addr{}, fmt.Errorf("too many forwarded addresses")
	}
	for i := len(parts) - 1; i >= 0 && isTrusted(current); i-- {
		current, err = netip.ParseAddr(strings.TrimSpace(parts[i]))
		if err != nil {
			return netip.Addr{}, fmt.Errorf("invalid forwarded address: %w", err)
		}
		current = current.Unmap()
	}
	return current, nil
}

// TokenIssued returns the signing time of a form token (the time the
// form was shown; time trap). Only call it for verified tokens.
func TokenIssued(token string) (time.Time, bool) {
	timestamp, _, ok := strings.Cut(token, ".")
	if !ok {
		return time.Time{}, false
	}
	issued, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(issued, 0), true
}

// HoneypotName is the per-form name of the trap field: stable for the
// installation, different per form, not guessable across sites.
func (s *FormSecurity) HoneypotName(form string) string {
	return "website_" + s.sign("form-honeypot", form)[:8]
}

// JSToken is the value the form script copies into _js; it is bound to
// the form and the token time, so it cannot be replayed elsewhere.
func (s *FormSecurity) JSToken(form, token string) string {
	timestamp, _, _ := strings.Cut(token, ".")
	return s.sign("form-js", form, timestamp)[:24]
}

const (
	flowLifetime   = 6 * time.Hour
	maxFlowEntries = 5
)

// FlowLifetime is how long a form flow stays valid after its last
// step (sliding: every step renews it).
func FlowLifetime() time.Duration { return flowLifetime }

var flowNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)

// SignFlows turns the visitor's running form flows (flow name →
// object id) into a signed, expiring cookie value. The object ids
// never reach the page; only this HttpOnly cookie carries them.
func (s *FormSecurity) SignFlows(flows map[string]int64, now time.Time) (string, error) {
	if len(flows) == 0 || len(flows) > maxFlowEntries {
		return "", fmt.Errorf("invalid flow count")
	}
	names := make([]string, 0, len(flows))
	for name, id := range flows {
		if !flowNamePattern.MatchString(name) || id < 1 {
			return "", fmt.Errorf("invalid flow entry")
		}
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, name+":"+strconv.FormatInt(flows[name], 10))
	}
	payload := base64.RawURLEncoding.EncodeToString([]byte(strings.Join(parts, ",")))
	timestamp := strconv.FormatInt(now.Unix(), 10)
	signature := s.sign("form-flow", timestamp, payload)
	return timestamp + flashSeparator + payload + flashSeparator + signature, nil
}

// VerifyFlows validates a flow cookie value; nil when invalid or
// expired.
func (s *FormSecurity) VerifyFlows(value string, now time.Time) map[string]int64 {
	timestamp, rest, ok := strings.Cut(value, flashSeparator)
	if !ok {
		return nil
	}
	payload, signature, ok := strings.Cut(rest, flashSeparator)
	if !ok || len(signature) != sha256.Size*2 {
		return nil
	}
	issued, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return nil
	}
	when := time.Unix(issued, 0)
	if when.After(now.Add(time.Minute)) || now.Sub(when) > flowLifetime {
		return nil
	}
	if !hmac.Equal([]byte(signature), []byte(s.sign("form-flow", timestamp, payload))) {
		return nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return nil
	}
	flows := map[string]int64{}
	for _, part := range strings.Split(string(raw), ",") {
		name, idText, ok := strings.Cut(part, ":")
		id, err := strconv.ParseInt(idText, 10, 64)
		if !ok || err != nil || id < 1 || !flowNamePattern.MatchString(name) {
			return nil
		}
		flows[name] = id
	}
	if len(flows) == 0 || len(flows) > maxFlowEntries {
		return nil
	}
	return flows
}

// FlowsIssued returns the signing time of a flow cookie value. Only call
// it for verified values.
func FlowsIssued(value string) time.Time {
	timestamp, _, _ := strings.Cut(value, flashSeparator)
	issued, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(issued, 0)
}

// FlowEndKey is the key under which the end of a flow is stored.
func (s *FormSecurity) FlowEndKey(name string, objectID int64) string {
	return "form-flow-end:" + s.sign("form-flow-end", name, strconv.FormatInt(objectID, 10))
}
