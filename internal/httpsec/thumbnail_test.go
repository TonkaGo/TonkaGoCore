package httpsec

import (
	"net/http/httptest"
	"testing"
)

func TestThumbnailDeliveryChange(t *testing.T) {
	req := httptest.NewRequest("GET", "/thumb", nil)
	var tag string
	for _, disposition := range []string{"", "attachment", ""} {
		w := httptest.NewRecorder()
		w.Header().Set("Content-Disposition", disposition)
		req.Header.Set("If-None-Match", tag)
		if ThumbnailNotModified(w, req, "same-file") {
			t.Fatal("stale delivery headers reused")
		}
		tag = w.Header().Get("ETag")
		req.Header.Set("If-None-Match", tag)
		if !ThumbnailNotModified(w, req, "same-file") || w.Code != 304 {
			t.Fatal("unchanged response was not revalidated")
		}
	}
}
