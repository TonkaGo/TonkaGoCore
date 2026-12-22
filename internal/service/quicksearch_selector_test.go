package service

import (
	"fmt"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestSelectorSearchHonoursPathRightsBeforeLimit(t *testing.T) {
	db := dbtest.New(t)
	for i := 0; i < 101; i++ {
		name := fmt.Sprintf("selector-%03d", i)
		if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO assets (filename, path, type) VALUES ($1, $2, 'image')`, name, "/hidden/"+name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO assets (filename, path, type) VALUES ('selector-visible', '/visible/selector-visible', 'image')`); err != nil {
		t.Fatal(err)
	}
	search := NewQuickSearchService(store.NewQuickSearch(db.Queries()), nil)
	access := core.UserAccess{Workspaces: []core.WorkspaceGrant{
		{RoleID: 1, ElementType: core.ElementAsset, PathPrefix: "/", Rights: core.PathRights{List: true, View: true}},
		{RoleID: 1, ElementType: core.ElementAsset, PathPrefix: "/hidden", Rights: core.PathRights{}},
	}}
	hits, err := search.SearchSelector(db.Ctx, access, "asset", "selector", []string{"image"}, nil, 1)
	if err != nil || len(hits) != 1 || hits[0].Path != "/visible/selector-visible" {
		t.Fatalf("selector hits = %v, %v", hits, err)
	}
}
