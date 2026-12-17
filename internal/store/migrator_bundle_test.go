package store

import "testing"

func TestBundleRegistryTable(t *testing.T) {
	cases := map[string]string{"ai": "goose_bundle_ai", "Shop-Pro": "goose_bundle_shop_pro", "news.letter": "goose_bundle_news_letter"}
	for key, want := range cases {
		got, err := BundleRegistryTable(key)
		if err != nil || got != want {
			t.Fatalf("%s: got %q (%v), want %q", key, got, err, want)
		}
	}
	for _, bad := range []string{"", "--", "; drop"} {
		if got, err := BundleRegistryTable(bad); err == nil && bad != "; drop" {
			t.Fatalf("%q accepted as %q", bad, got)
		}
	}
	if got, _ := BundleRegistryTable("; drop"); got != "goose_bundle_drop" {
		t.Fatalf("unsafe characters kept: %q", got)
	}
}
