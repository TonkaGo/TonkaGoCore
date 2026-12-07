package service

import (
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestFormTokenScopeAndExpiry(t *testing.T) {
	security, err := NewFormSecurity(strings.Repeat("x", 64))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	nonce, token, err := security.IssueToken("", "example.test", 7, now)
	if err != nil || !security.VerifyToken(nonce, token, "example.test", 7, now) {
		t.Fatalf("issue token: %v", err)
	}
	if security.VerifyToken(nonce, token, "other.test", 7, now) ||
		security.VerifyToken(nonce, token, "example.test", 8, now) ||
		security.VerifyToken(strings.Repeat("0", 64), token, "example.test", 7, now) ||
		security.VerifyToken(nonce, token+"0", "example.test", 7, now) ||
		security.VerifyToken(nonce, token, "example.test", 7, now.Add(2*time.Hour+time.Second)) ||
		security.VerifyToken(nonce, token, "example.test", 7, now.Add(-time.Second)) {
		t.Fatal("invalid or expired form token accepted")
	}
	if _, err := NewFormSecurity("short"); err == nil {
		t.Fatal("short secret accepted")
	}
}

func TestFormClientIPTrustBoundary(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	tests := []struct {
		remote    string
		forwarded []string
		want      string
		fail      bool
	}{
		{"192.0.2.1:1234", []string{"198.51.100.1"}, "192.0.2.1", false},
		{"10.0.0.1:1234", []string{"198.51.100.9, 10.1.1.1"}, "198.51.100.9", false},
		{"10.0.0.1:1234", []string{"203.0.113.1, 198.51.100.9"}, "198.51.100.9", false},
		{"10.0.0.1:1234", []string{"invalid"}, "", true},
		{"not-an-address", nil, "", true},
	}
	for _, tt := range tests {
		got, err := FormClientIP(tt.remote, tt.forwarded, trusted)
		if (err != nil) != tt.fail || !tt.fail && got.String() != tt.want {
			t.Errorf("%s %v = %v, %v; want %s", tt.remote, tt.forwarded, got, err, tt.want)
		}
	}
}
