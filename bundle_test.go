package tonkago

import (
	"io"
	"net/http"
	"testing"
)

type testBundle struct{}

func (testBundle) Manifest() BundleManifest {
	return BundleManifest{
		Key: "test", Name: "Test Bundle", Version: "1.0.0",
		Navigation: []BundleNavigationItem{{Key: "test", Label: "Test", Route: "/admin/plugins/test"}},
	}
}

func (testBundle) AdminHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "test bundle")
	})
}

func TestWithBundle(t *testing.T) {
	options := &runOptions{}
	WithBundle(testBundle{})(options)
	if len(options.bundles) != 1 {
		t.Fatalf("bundles = %d, want 1", len(options.bundles))
	}
	if options.bundles[0].Manifest().Key != "test" {
		t.Fatalf("bundle key = %q, want test", options.bundles[0].Manifest().Key)
	}
}

func TestWithBundleIgnoresNil(t *testing.T) {
	options := &runOptions{}
	WithBundle(nil)(options)
	if len(options.bundles) != 0 {
		t.Fatalf("bundles = %d, want 0", len(options.bundles))
	}
}
