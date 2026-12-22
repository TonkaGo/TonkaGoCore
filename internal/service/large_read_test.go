package service_test

import (
	"context"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/search"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/site"
)

func TestLargeReadBudget(t *testing.T) {
	db, objects := newFormFixtures(t)
	ctx := db.Ctx
	mustFormClass(t, db, `{"fields":[{"name":"title","type":"input","localized":true}]}`)
	_, err := db.Pool.Exec(ctx, `
 INSERT INTO documents(site_id,key,path,type,published) VALUES(1,'menu','/menu','folder',true);
 INSERT INTO documents(site_id,parent_id,key,path,type,published)
 SELECT 1,d.id,'item'||i,'/menu/item'||i,'document',true FROM documents d CROSS JOIN generate_series(1,500) i WHERE d.path='/menu';
 INSERT INTO objects(key,path,type,published,class_id,data)
 SELECT 'item'||i,'/item'||i,'object',true,c.id,'{"title":{"de":"Stuhl"}}'::jsonb FROM object_classes c CROSS JOIN generate_series(1,1000) i WHERE c.key='FormEntry';
 INSERT INTO assets(filename,path,type) SELECT 'item'||i,'/item'||i,'folder' FROM generate_series(1,1000) i;`)
	if err != nil {
		t.Fatal(err)
	}
	q := db.Queries()
	docs := store.NewDocuments(db.Pool, q)
	serviceDocs := service.NewDocumentService(docs, store.NewVersions(q))
	root, err := docs.GetByPath(ctx, "/menu")
	if err != nil || root == nil {
		t.Fatal(err)
	}
	mark := db.Pool.Stat().AcquireCount()
	budget := func(label string, max int64) {
		now := db.Pool.Stat().AcquireCount()
		t.Logf("%s: %d database acquisitions", label, now-mark)
		if now-mark > max {
			t.Errorf("%s: got %d acquisitions, want at most %d", label, now-mark, max)
		}
		mark = now
	}
	rows, err := serviceDocs.NavigationForSite(ctx, root, &core.Site{RootDocumentID: &root.ID})
	if err != nil || len(rows) != 500 {
		t.Fatal(len(rows), err)
	}
	budget("navigation", 1)
	page, err := service.NewPageObjectReader(objects, "de").List(ctx, site.ObjectFilter{ClassKey: "FormEntry", PerPage: 100})
	if err != nil || len(page.Items) != 100 || page.Items[99].Data["title"] != "Stuhl" {
		t.Fatal(len(page.Items), err)
	}
	budget("localized listing", 3)
	roots, err := docs.ListRoots(ctx)
	if err != nil || len(roots) == 0 {
		t.Fatal(err)
	}
	assets, err := store.NewAssets(db.Pool, q).ListRoots(ctx)
	if err != nil || len(assets) != 1000 {
		t.Fatal(len(assets), err)
	}
	items, err := store.NewObjects(db.Pool, q).ListRoots(ctx)
	if err != nil || len(items) != 1000 {
		t.Fatal(len(items), err)
	}
	for _, node := range items {
		if node.TreeClassKey == nil || *node.TreeClassKey != "FormEntry" || node.TreeClassName == nil {
			t.Fatal("missing object tree class label")
		}
	}
	budget("three trees including class labels", 3)
	assetStore := store.NewAssets(db.Pool, q)
	grid := service.NewAssetService(assetStore, nil, nil)
	deps := service.NewDependenciesService(store.NewDependencies(q, docs, assetStore, store.NewObjects(db.Pool, q)))
	deps.SetTreeServices(serviceDocs, grid)
	for _, column := range []string{"filename", "linked"} {
		result, e := grid.Grid(ctx, adminAccess(), core.AssetGridFilter{Sort: column, Direction: "asc", Page: 40, PerPage: 25})
		if e != nil || len(result.Items) != 25 || result.Total != 1000 {
			t.Fatalf("asset grid %s: %d %d %v", column, len(result.Items), result.Total, e)
		}
		budget("asset page 40 by "+column, 4)
	}
	index := indexedPaths{hits: []search.Hit{
		{Kind: "object", ID: items[0].ID, Path: "/old"},
		{Kind: "asset", ID: assets[0].ID, Path: "/old"},
		{Kind: "document", ID: root.ID, Path: "/hidden"},
		{Kind: "document", ID: 9999999, Path: "/gone"},
	}}
	access := core.UserAccess{Workspaces: []core.WorkspaceGrant{
		{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/", Rights: core.PathRights{List: true, View: true}},
		{RoleID: 1, ElementType: core.ElementAsset, PathPrefix: "/", Rights: core.PathRights{List: true, View: true}},
		{RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/", Rights: core.PathRights{List: true, View: true}},
		{RoleID: 1, ElementType: core.ElementAsset, PathPrefix: assets[0].Path, Rights: core.PathRights{}},
	}}
	quick := service.NewQuickSearchService(store.NewQuickSearch(q), search.NewService(index))
	hits, err := quick.Search(ctx, access, "item", 10)
	if err != nil || len(hits) != 2 || hits[0].Path != items[0].Path || hits[1].Path != root.Path {
		t.Fatalf("visible hits: %+v %v", hits, err)
	}
	budget("indexed search path checks", 1)

}

type indexedPaths struct {
	search.Engine
	hits []search.Hit
}

func (i indexedPaths) Search(context.Context, search.Query) (search.Result, error) {
	return search.Result{Hits: i.hits}, nil
}
