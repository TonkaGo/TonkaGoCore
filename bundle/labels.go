package bundle

import (
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"net/http"
)

// Translator exposes the existing Core translation callback for Go
// templates. There is no bundle-specific catalog lookup or persistence.
func Translator(r *http.Request) func(string) string {
	if t := bundleaccess.Translator(r.Context()); t != nil {
		return t
	}
	return func(text string) string { return text }
}

// RequestAccess reads only the identity installed by the Core plugin guard.
// The second result is false outside an authenticated plugin request.
func RequestAccess(r *http.Request) (Access, bool) {
	return bundleaccess.FromRequest(r.Context())
}
