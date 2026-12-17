package render

import (
	"context"
	"testing"
)

// Website settings: text as is, document/asset links resolved, objects
// only reachable by id.
func TestWebsiteSettingKinds(t *testing.T) {
	settings := map[string][2]string{
		"claim":   {"Hallo", "text"},
		"imprint": {"12", "document"},
		"logo":    {"34", "asset"},
		"owner":   {"56", "object"},
		"broken":  {"abc", "asset"},
	}
	view := &DocumentView{ctx: context.Background()}
	view.websiteResolver = func(_ context.Context, name string) (string, string, error) {
		entry := settings[name]
		return entry[0], entry[1], nil
	}
	view.urlResolver = func(_ context.Context, id int64, absolute bool) (string, error) {
		if absolute {
			return "https://example.test/imprint", nil
		}
		return "/imprint", nil
	}
	view.siteURLBuilder = func(path string, absolute bool) string { return "https://example.test" + path }

	for _, tc := range []struct {
		name, path, url string
		id              int64
	}{
		{"claim", "Hallo", "Hallo", 0},
		{"imprint", "/imprint", "https://example.test/imprint", 12},
		{"logo", "/asset/34", "https://example.test/asset/34", 34},
		{"owner", "", "", 56},
		{"broken", "", "", 0},
		{"missing", "", "", 0},
	} {
		if got := view.Website(tc.name); got != tc.path {
			t.Errorf("Website(%s) = %q, want %q", tc.name, got, tc.path)
		}
		if got := view.WebsiteURL(tc.name); got != tc.url {
			t.Errorf("WebsiteURL(%s) = %q, want %q", tc.name, got, tc.url)
		}
		if got := view.WebsiteID(tc.name); got != tc.id {
			t.Errorf("WebsiteID(%s) = %d, want %d", tc.name, got, tc.id)
		}
	}
}
