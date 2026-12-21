package httpsec

import (
	"mime"
	"net/http"
	"strings"
	"unicode"
)

// AssetHeaders applies the same browser policy to originals and older versions.
func AssetHeaders(h http.Header, mediaType, filename string, download bool) {
	kind, _, err := mime.ParseMediaType(mediaType)
	if err != nil || !strings.Contains(kind, "/") || strings.IndexFunc(mediaType, unicode.IsControl) >= 0 {
		mediaType = "application/octet-stream"
		download = true
	}
	h.Set("Content-Type", mediaType)
	h.Set("X-Content-Type-Options", "nosniff")
	switch {
	case kind == "image/svg+xml":
		h.Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'")
	case kind == "text/html", kind == "text/xml", kind == "application/xml", strings.HasSuffix(kind, "+xml"), strings.HasSuffix(kind, "javascript"), strings.HasSuffix(kind, "ecmascript"):
		download = true
		h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	}
	if download {
		params := map[string]string{}
		if filename != "" {
			params["filename"] = strings.Map(func(r rune) rune {
				if unicode.IsControl(r) {
					return -1
				}
				return r
			}, filename)
		}
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", params))
	}
}
