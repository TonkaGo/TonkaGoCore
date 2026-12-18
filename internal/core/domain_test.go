package core

import "testing"

func TestDomainHost(t *testing.T) {
	for domain, want := range map[string]string{
		"localhost": "localhost", "localhost:8080": "localhost", "www.example.ch": "www.example.ch",
		"127.0.0.1:80": "127.0.0.1", "::1": "::1", "": "",
	} {
		if got := DomainHost(domain); got != want {
			t.Errorf("DomainHost(%q) = %q, want %q", domain, got, want)
		}
	}
}
