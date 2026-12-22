package service_test

import (
	"context"
	"html/template"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/site"
)

func TestRenderTrees(t *testing.T) {
	db, objects := newFormFixtures(t)
	ctx := db.Ctx
	_, err := db.Pool.Exec(ctx, `
 INSERT INTO documents(site_id,key,path,type,published) VALUES(1,'menu','/menu','document',true),(1,'outside','/outside','document',true);
 UPDATE sites SET root_document_id=(SELECT id FROM documents WHERE path='/menu') WHERE id=1;
 INSERT INTO documents(site_id,parent_id,key,path,type,published,nav_hidden)
 SELECT 1,d.id,k,'/menu/'||k,'document',k!='draft',k='hidden' FROM documents d CROSS JOIN unnest(ARRAY['beta','alpha','draft','hidden']) k WHERE d.path='/menu';
 INSERT INTO sites(key,name,default_language) VALUES('second','Second','de');
 INSERT INTO documents(site_id,key,path,type,published) SELECT id,'other','/menu/other','document',true FROM sites WHERE key='second';
 INSERT INTO assets(filename,path,type)VALUES('media','/media','folder');
 INSERT INTO assets(filename,path,type,parent_id)SELECT 'photos','/media/photos','folder',id FROM assets WHERE path='/media';
 INSERT INTO objects(key,path,type,published)VALUES('posts','/posts','folder',true);
 INSERT INTO objects(key,path,type,published,parent_id)SELECT 'news','/posts/news','folder',true,id FROM objects WHERE path='/posts';
 `)
	if err != nil {
		t.Fatal(err)
	}
	q := db.Queries()
	state := &service.AppState{Documents: service.NewDocumentService(store.NewDocuments(db.Pool, q), store.NewVersions(q)), Objects: objects, Assets: service.NewAssetService(store.NewAssets(db.Pool, q), nil, nil)}
	view := &render.DocumentView{}
	service.BindTrees(ctx, state, view, 1, nil)
	docs := view.Tree.Documents
	root := docs.ByPath("/menu")
	if root == nil || root.URL != "/" || docs.ByPath("/outside") != nil || docs.ByPath("/menu/other") != nil || docs.ByPath("/menu/draft") != nil {
		t.Fatal(root)
	}
	view.SetPropertyResolver(func(context.Context, string) (*render.PropertyValue, error) {
		return &render.PropertyValue{ID: root.ID, Type: "document", Path: root.Path}, nil
	})
	tmpl := template.Must(template.New("menu").Parse(`{{with .Doc.Tree.Documents.Property "menu_root"}}{{range $.Doc.Tree.Documents.Children .ID ($.Doc.TreeOptions "label" true 10 "" true)}}{{.URL}} {{end}}{{end}}`))
	var out strings.Builder
	if err := tmpl.Execute(&out, map[string]any{"Doc": view}); err != nil || out.String() != "/beta /alpha " {
		t.Fatal(err, out.String())
	}
	mark := db.Pool.Stat().AcquireCount()
	docs.ByID(root.ID).Label = "changed by caller"
	if docs.ByID(root.ID).Label == "changed by caller" {
		t.Fatal("shared mutable tree node")
	}
	out.Reset()
	example := template.Must(template.New("documented").Parse(`{{ with .Doc.Tree.Documents.Property "menu_root" }}
  {{ $options := $.Doc.TreeOptions "label" false 20 "" true }}
  {{ with $.Doc.Tree.Documents.Children .ID $options }}
    <nav>
      {{ range . }}<a href="{{ .URL }}">{{ .Label }}</a>{{ end }}
    </nav>
  {{ end }}
{{ end }}
`))
	if err := example.Execute(&out, map[string]any{"Doc": view}); err != nil || strings.Join(strings.Fields(out.String()), " ") != `<nav> <a href="/alpha">alpha</a><a href="/beta">beta</a> </nav>` {
		t.Fatal(err, out.String())
	}
	if count := db.Pool.Stat().AcquireCount() - mark; count != 0 {
		t.Fatalf("repeated navigation used %d extra database acquisitions", count)
	}
	c := site.NewContext(ctx, site.DocumentRequest{Tree: view.Tree})
	if c.Tree.Assets.Property("menu_root") != nil {
		t.Fatal("wrong property type")
	}
	for path, tree := range map[string]site.Tree{"/media": c.Tree.Assets, "/posts": c.Tree.Objects, "/menu": c.Tree.Documents} {
		n := tree.ByPath(path)
		if n == nil || !tree.HasChildren(n.ID) {
			t.Fatal(path, n)
		}
		items := tree.Descendants(n.ID, site.TreeOptions{Limit: 1})
		if len(items) != 1 || tree.Parent(items[0].ID).ID != n.ID || tree.ByID(n.ID).Path != path {
			t.Fatal(path, items)
		}
	}
	if len(docs.Siblings(docs.ByPath("/menu/alpha").ID)) != 2 {
		t.Fatal("siblings")
	}
	pv := &render.DocumentView{}
	service.BindTrees(ctx, state, pv, 1, &core.UserAccess{Workspaces: []core.WorkspaceGrant{{RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/menu", Rights: core.RightsAll}, {RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/menu/beta", Rights: core.RightsNone}}})
	if pv.Tree.Documents.ByPath("/menu/draft") == nil || pv.Tree.Documents.ByPath("/menu/beta") != nil || pv.Tree.Assets.ByPath("/media") != nil || len(pv.Tree.Documents.Children(root.ID)) != 3 {
		t.Fatal("preview rights")
	}
}
