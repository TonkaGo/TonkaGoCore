// Package outbound provides HTTP policies for Core services and external bundles.
package outbound

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
)

var errDestination = errors.New("outbound destination is not permitted")

func port(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}

// SameOrigin compares scheme, host and effective port. Credentials in a
// destination URL are never accepted.
func SameOrigin(base, target *url.URL) bool {
	return base != nil && target != nil && target.User == nil && target.Hostname() != "" &&
		(base.Scheme == "https" || base.Scheme == "http") && base.Scheme == target.Scheme &&
		strings.EqualFold(base.Hostname(), target.Hostname()) && port(base) == port(target)
}

// SameOriginRedirect confines requests with credentials or private access
// to the configured origin.
func SameOriginRedirect(req *http.Request, via []*http.Request) error {
	if len(via) == 0 || len(via) >= 5 || !SameOrigin(via[0].URL, req.URL) {
		return errDestination
	}
	return nil
}

// PublicClient is for untrusted HTTP(S) destinations. Connections are direct
// so Control can check each resolved address immediately before connecting.
// Cross-origin redirects are for anonymous, bodyless downloads only.
func PublicClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil || BlockedIP(net.ParseIP(host)) {
			return errDestination
		}
		return nil
	}}
	transport := &http.Transport{
		TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: 30 * time.Second,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(address)
			if err != nil || BlockedHost(host) {
				return nil, errDestination
			}
			return dialer.DialContext(ctx, network, address)
		},
	}
	return &http.Client{Transport: transport, Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) == 0 || len(via) >= 5 || req.URL.User != nil || BlockedHost(req.URL.Hostname()) ||
			(req.URL.Scheme != "https" && req.URL.Scheme != "http") ||
			(via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https") {
			return errDestination
		}
		req.Header.Del("Referer")
		if !SameOrigin(via[0].URL, req.URL) {
			if via[0].Method != http.MethodGet && via[0].Method != http.MethodHead || via[0].Body != nil {
				return errDestination
			}
			// Remove copied headers including Referer, cookies and custom API keys.
			req.Header = http.Header{}
			for _, name := range []string{"Accept", "User-Agent"} {
				if value := via[0].Header.Get(name); value != "" {
					req.Header.Set(name, value)
				}
			}
		}
		return nil
	}}
}

// blockedNets are special ranges the net package does not classify.
var blockedNets = func() []*net.IPNet {
	var nets []*net.IPNet
	for _, cidr := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4",
		"64:ff9b:1::/48", // local NAT64
		"2001::/32",      // Teredo
		"fec0::/10",      // old site-local addresses
	} {
		_, block, err := net.ParseCIDR(cidr)
		if err != nil {
			panic(err)
		}
		nets = append(nets, block)
	}
	return nets
}()

// embeddedIPv4 returns the IPv4 address an address stands for: mapped
// (::ffff:a.b.c.d), compatible (::a.b.c.d), NAT64 (64:ff9b::/96) and
// 6to4 (2002::/16). A translating network routes them to that address.
func embeddedIPv4(ip net.IP) net.IP {
	if v4 := ip.To4(); v4 != nil {
		return v4
	}
	v6 := ip.To16()
	switch {
	case v6 == nil:
		return nil
	case bytes.Equal(v6[:12], make([]byte, 12)),
		bytes.Equal(v6[:12], []byte{0, 0x64, 0xff, 0x9b, 0, 0, 0, 0, 0, 0, 0, 0}):
		return v6[12:16]
	case v6[0] == 0x20 && v6[1] == 0x02:
		return v6[2:6]
	}
	return nil
}

// BlockedIP rejects local, private and special-purpose addresses.
func BlockedIP(ip net.IP) bool {
	if v4 := embeddedIPv4(ip); v4 != nil {
		ip = v4
	}
	for _, block := range blockedNets {
		if block.Contains(ip) {
			return true
		}
	}
	return !ip.IsGlobalUnicast() || ip.IsPrivate()
}

// BlockedHost checks literal names and addresses before dialing.
func BlockedHost(host string) bool {
	host = strings.TrimRight(strings.ToLower(strings.TrimSpace(host)), ".")
	if host == "" || strings.Contains(host, "%") || host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return BlockedIP(ip)
	}
	return false
}
