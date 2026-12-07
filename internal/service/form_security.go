package service

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

const formTokenLifetime = 2 * time.Hour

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

func (s *FormSecurity) RateKey(address netip.Addr, documentID int64) string {
	return s.sign("form-rate-limit", address.Unmap().String(), strconv.FormatInt(documentID, 10))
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
