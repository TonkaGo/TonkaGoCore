package httpsec

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"strings"
)

// ThumbnailNotModified is called only after authenticating the request
// and checking current visibility. The backing key includes the effective
// rendering options, asset checksum, crop and focus point.
func ThumbnailNotModified(w http.ResponseWriter, r *http.Request, key string) bool {
	w.Header().Set("Cache-Control", "private, no-cache, must-revalidate")
	if key == "" {
		return false
	}
	// A browser must drop the old attachment header when delivery changes.
	if disposition := w.Header().Get("Content-Disposition"); disposition != "" {
		key += "\x00" + disposition
	}
	tag := fmt.Sprintf(`"%x"`, sha256.Sum256([]byte(key)))
	w.Header().Set("ETag", tag)
	for _, value := range r.Header.Values("If-None-Match") {
		for _, item := range strings.Split(value, ",") {
			token := strings.TrimSpace(item)
			if token == "*" || strings.TrimPrefix(token, "W/") == tag {
				w.WriteHeader(http.StatusNotModified)
				return true
			}
		}
	}
	return false
}
