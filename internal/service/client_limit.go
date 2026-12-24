package service

import (
	"fmt"
	"net/http"
	"net/netip"
	"time"
)

// ClientAddress is the address of the visitor. X-Forwarded-For counts only
// when the request comes from a trusted proxy.
func (state *AppState) ClientAddress(r *http.Request) (netip.Addr, error) {
	return FormClientIP(r.RemoteAddr, r.Header.Values("X-Forwarded-For"), state.Config.TrustedProxies)
}

// AllowClient counts one request of the client address against the form
// rate limit. A positive duration means the limit is reached. It backs
// public bundle routes; site forms keep one limit per document.
func (state *AppState) AllowClient(r *http.Request) (time.Duration, error) {
	if state.FormLimits == nil || state.Config.FormRateLimit < 1 || state.Config.FormRateWindow < 1 {
		return 0, fmt.Errorf("form rate limit is not configured")
	}
	security, err := NewFormSecurity(state.Config.SessionSecret)
	if err != nil {
		return 0, err
	}
	client, err := state.ClientAddress(r)
	if err != nil {
		return 0, err
	}
	allowed, until, err := state.FormLimits.Consume(r.Context(), security.RateKey(client, 0), state.Config.FormRateLimit, state.Config.FormRateWindow)
	if err != nil {
		return 0, err
	}
	if allowed {
		return 0, nil
	}
	return max(time.Until(until), time.Second), nil
}
