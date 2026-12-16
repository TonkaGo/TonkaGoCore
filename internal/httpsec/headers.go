// Package httpsec sets the baseline security headers on every response.
// Handlers may still set their own values; the middleware only fills in
// what a handler left out, so an endpoint that must be framed or must not
// send a referrer keeps its decision.
package httpsec

import "net/http"

// Headers returns middleware that sets the baseline headers. frameOptions is
// the default X-Frame-Options value ("SAMEORIGIN" for the public site).
func Headers(frameOptions string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			setIfMissing(h, "X-Content-Type-Options", "nosniff")
			setIfMissing(h, "Referrer-Policy", "strict-origin-when-cross-origin")
			if frameOptions != "" {
				setIfMissing(h, "X-Frame-Options", frameOptions)
			}
			next.ServeHTTP(w, r)
		})
	}
}

func setIfMissing(h http.Header, key, value string) {
	if h.Get(key) == "" {
		h.Set(key, value)
	}
}
