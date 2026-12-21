package bundle

import (
	"github.com/tonkago/tonkago/internal/bundleaccess"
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
