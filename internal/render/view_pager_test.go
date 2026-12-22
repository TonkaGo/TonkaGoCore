package render

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

type fakeLister struct{ filter core.ObjectListFilter }

func (f *fakeLister) ListForTemplate(_ context.Context, filter core.ObjectListFilter) (core.ObjectListPage, error) {
	f.filter = filter
	return core.ObjectListPage{Items: []core.ObjectSummary{{ID: 1, Key: "a"}}, Page: filter.Page, PerPage: 5, Total: 42, Pages: 9}, nil
}

func (f *fakeLister) ObjectForTemplate(context.Context, *int64, string) (*core.ObjectSummary, error) {
	return nil, nil
}

func TestObjectListPagesFromTheRequest(t *testing.T) {
	lister := &fakeLister{}
	view := NewDocumentView(context.Background(), nil, nil, nil, nil, false, lister)
	view.SetRequest("/news", url.Values{"page": {"3"}, "q": {"x"}})

	list := view.Object().List("news", Options{"per_page": 5})
	if lister.filter.Page != 3 {
		t.Fatalf("page %d, want 3 from ?page=", lister.filter.Page)
	}
	if list.Pager == nil || list.Pager.Page != 3 || list.Pager.Pages != 9 {
		t.Fatalf("pager wrong: %+v", list.Pager)
	}
	if list.Pager.Next == nil || list.Pager.Next.URL != "/news?page=4&q=x" {
		t.Errorf("next link: %+v", list.Pager.Next)
	}
	if !strings.Contains(string(list.Pager.Render()), `aria-current="page"`) {
		t.Error("render misses the current page")
	}

	view.Object().List("news", Options{"page": 2})
	if lister.filter.Page != 2 {
		t.Errorf("explicit page ignored: %d", lister.filter.Page)
	}
	view.SetRequest("/news", url.Values{"seite": {"6"}})
	view.Object().List("news", Options{"page_param": "seite"})
	if lister.filter.Page != 6 {
		t.Errorf("page_param ignored: %d", lister.filter.Page)
	}
	if view.Query("seite") != "6" {
		t.Error("Query accessor wrong")
	}
}

func TestAssetImageEmptyRendersNothing(t *testing.T) {
	view := NewDocumentView(context.Background(), nil, nil, nil, nil, false, nil)
	for _, value := range []any{nil, "", "  "} {
		if html, err := view.Asset().Image(value, "card"); err != nil || html != "" {
			t.Errorf("value %v: %q %v", value, html, err)
		}
	}
}

type routeObject struct {
	ID  int64
	Key string
}

func TestRouteBuildsFromDictObjectAndScalar(t *testing.T) {
	view := NewDocumentView(context.Background(), nil, nil, nil, nil, false, nil)
	var got map[string]string
	view.SetRouteBuilder(func(name string, values map[string]string) (string, error) {
		got = values
		return "/" + name, nil
	})
	if _, err := view.Route("a", map[string]any{"id": routeObject{ID: 7}, "slug": "x"}); err != nil || got["id"] != "7" || got["slug"] != "x" {
		t.Errorf("dict: %v %v", got, err)
	}
	if _, err := view.Route("a", &routeObject{ID: 9, Key: "k"}); err != nil || got["id"] != "9" || got["key"] != "k" {
		t.Errorf("object: %v %v", got, err)
	}
	if _, err := view.Route("a", 5); err != nil || got["id"] != "5" {
		t.Errorf("scalar: %v %v", got, err)
	}
	view.SetRoute("shop", map[string]string{"id": "3"})
	if view.RouteName() != "shop" || view.RouteParam("id") != "3" || view.RouteParams()["id"] != "3" {
		t.Error("route state wrong")
	}
	plain := NewDocumentView(context.Background(), nil, nil, nil, nil, false, nil)
	if _, err := plain.Route("a"); err == nil {
		t.Error("route without builder succeeded")
	}
}

func TestPaginateCutsASlice(t *testing.T) {
	view := NewDocumentView(context.Background(), nil, nil, nil, nil, false, nil)
	view.SetRequest("/list", url.Values{"page": {"2"}})
	items := []int{1, 2, 3, 4, 5, 6, 7}
	page, err := view.Paginate(items, 3)
	if err != nil {
		t.Fatal(err)
	}
	got := page.Items.([]int)
	if len(got) != 3 || got[0] != 4 || page.Pager.Pages != 3 || page.Pager.Page != 2 {
		t.Errorf("page: %v %+v", got, page.Pager)
	}
	if _, err := view.Paginate("nope", 3); err == nil {
		t.Error("non-list accepted")
	}
}
