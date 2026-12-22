package tonkago

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
)

type testBundle struct{}

func (testBundle) Manifest() BundleManifest {
	return BundleManifest{
		Key: "test", Name: "Test Bundle", Version: "1.0.0",
		Navigation: []BundleNavigationItem{{Key: "test", Label: "Test", Route: "/admin/plugins/test"}},
	}
}

func TestPluginNavigationSidebar(t *testing.T) {
	navigation := pluginNavigation([]BundleNavigationItem{
		{Key: "shop", Label: "Shop", Route: "/admin/plugins/shop", Sidebar: true},
		{Key: "orders", Label: "Orders", Route: "/admin/plugins/shop/orders"},
	})
	payload, err := json.Marshal(navigation)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(payload), `"sidebar":true`) != 1 || strings.Contains(string(payload), `"sidebar":false`) {
		t.Fatalf("navigation = %s", payload)
	}
}

func TestPluginNavigationGroup(t *testing.T) {
	navigation := pluginNavigation([]BundleNavigationItem{
		{Key: "audit", Label: "Audit", Route: "/admin/plugins/seo", Group: "seo"},
		{Key: "plain", Label: "Plain", Route: "/admin/plugins/x"},
	})
	payload, err := json.Marshal(navigation)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(payload), `"group":"seo"`) != 1 || strings.Count(string(payload), `"group"`) != 1 {
		t.Fatalf("group must be sent only for assigned entries: %s", payload)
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

type catalogBundle struct{}

func (catalogBundle) Manifest() BundleManifest   { return BundleManifest{Key: "catalog"} }
func (catalogBundle) AdminHandler() http.Handler { return nil }
func (catalogBundle) Translations() []bundle.TranslationCatalog {
	return []bundle.TranslationCatalog{
		{Domain: "studio", Rows: []bundle.TranslationRow{{Key: "common.save", Language: "en", Text: "Save"}}},
		{Domain: "shop", Rows: []bundle.TranslationRow{{Key: "checkout.title", Language: "en", Text: "Checkout"}}},
	}
}

func TestCollectBundleCatalogs(t *testing.T) {
	rows := collectBundleCatalogs([]Bundle{catalogBundle{}, testBundle{}})
	if len(rows) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	if rows[0].Domain != "studio" || rows[0].Key != "common.save" || rows[1].Domain != "shop" {
		t.Fatalf("rows = %+v", rows)
	}
}
