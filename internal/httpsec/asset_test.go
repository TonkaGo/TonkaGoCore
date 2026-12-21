package httpsec

import (
	"mime"
	"net/http"
	"strings"
	"testing"
)

func TestAssetHeaders(t *testing.T) {
	for _, tc := range []struct {
		kind                          string
		download, attachment, sandbox bool
	}{
		{"Text/HTML; charset=UTF-8", false, true, true},
		{"application/xhtml+xml", false, true, true},
		{"image/svg+xml", false, false, true},
		{"text/javascript", false, true, true},
		{"image/jpeg", false, false, false},
		{"video/mp4", false, false, false},
		{"application/pdf", true, true, false},
		{"", false, true, false},
	} {
		h := http.Header{}
		AssetHeaders(h, tc.kind, "Grüsse\r\n.pdf", tc.download)
		if h.Get("X-Content-Type-Options") != "nosniff" || strings.Contains(h.Get("Content-Security-Policy"), "sandbox") != tc.sandbox || (h.Get("Content-Disposition") != "") != tc.attachment {
			t.Errorf("%q: %v", tc.kind, h)
		}
		if tc.attachment {
			kind, params, err := mime.ParseMediaType(h.Get("Content-Disposition"))
			if err != nil || kind != "attachment" || params["filename"] != "Grüsse.pdf" {
				t.Errorf("download: %v", h)
			}
		}
	}
}
