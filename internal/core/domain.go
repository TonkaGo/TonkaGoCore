package core

import (
	"net"
	"strings"
)

// DomainHost is the host name of a site domain without its port
// ("localhost:8080" -> "localhost").
func DomainHost(domain string) string {
	if net.ParseIP(domain) != nil {
		return domain
	}
	if host, port, found := strings.Cut(domain, ":"); found && !strings.Contains(port, ":") {
		return host
	}
	return domain
}
