package tonkago

import (
	"context"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/site"
)

type pageBundle struct {
	testBundle
	key   string
	pages []site.Registration
}

func (b pageBundle) Manifest() BundleManifest             { return BundleManifest{Key: b.key} }
func (b pageBundle) PageControllers() []site.Registration { return b.pages }

func TestMergePageControllers(t *testing.T) {
	page := func(template, value string) site.Registration {
		return site.Registration{Template: "site/documents/" + template + ".html", Controller: func(context.Context, site.DocumentRequest) (map[string]any, error) {
			return map[string]any{"from": value}, nil
		}}
	}
	shop := pageBundle{key: "shop", pages: []site.Registration{page("cart", "bundle"), page("catalog", "bundle")}}
	merged, err := mergePageControllers([]Bundle{testBundle{}, shop}, []site.Registration{page("cart", "project")})
	if err != nil || len(merged) != 2 {
		t.Fatalf("merged %d controllers: %v", len(merged), err)
	}
	for _, entry := range merged {
		values, _ := entry.Controller(context.Background(), site.DocumentRequest{})
		if want := map[string]string{"site/documents/cart.html": "project", "site/documents/catalog.html": "bundle"}[entry.Template]; values["from"] != want {
			t.Errorf("%s comes from %v", entry.Template, values["from"])
		}
	}
	other := pageBundle{key: "other", pages: shop.pages[:1]}
	if _, err := mergePageControllers([]Bundle{shop, other}, nil); err == nil {
		t.Fatal("two bundles with the same page were accepted")
	}
}
