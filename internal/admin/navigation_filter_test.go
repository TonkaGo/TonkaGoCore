package admin

import (
	"context"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestBundleHidesNavigation(t *testing.T) {
	plugin := PluginRegistration{Key: "shop", Navigation: []PluginNavigationItem{{Key: "orders"}, {Key: "reviews"}, {Key: "secret", Permission: "shop.manage"}}}
	keys := func() (list string) {
		for _, item := range plugin.visibleNavigation(context.Background(), core.UserAccess{}, "en") {
			list += item.Key + " "
		}
		return list
	}
	if got := keys(); got != "orders reviews " {
		t.Fatal(got)
	}
	// Showing an entry does not replace its permission.
	plugin.NavigationVisible = func(_ context.Context, key string) bool { return key != "reviews" }
	if got := keys(); got != "orders " {
		t.Fatal(got)
	}
}
