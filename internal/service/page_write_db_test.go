package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/storage"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
	"github.com/TonkaGo/TonkaGoCore/site"
)

type pageWriters struct {
	db *dbtest.DB
	service.PageContent
	service *service.ObjectService
	pages   *service.DocumentService
}

func newPageWriters(t *testing.T) pageWriters {
	t.Helper()
	db, objects := newFormFixtures(t)
	mustFormClass(t, db, formClassDefinition)
	queries := db.Queries()
	local, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	assetStore := store.NewAssets(db.Pool, queries)
	assets := service.NewAssetService(assetStore, assetStore, local)
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, queries), store.NewVersions(queries))
	documents.EnableRecycleBin()
	dependencies := service.NewDependenciesService(store.NewDependencies(queries, store.NewDocuments(db.Pool, queries), assetStore, store.NewObjects(db.Pool, queries)))
	dependencies.SetObjectService(objects)
	dependencies.SetTreeServices(documents, assets)
	return pageWriters{
		db: db, service: objects, pages: documents,
		PageContent: service.NewPageContent(objects, assets, documents, dependencies, "de"),
	}
}

type created struct {
	id      int64
	path    string
	updated bool
}

// creators runs the same rules on objects, assets and documents.
func (w pageWriters) creators() map[string]func(path string, options ...site.CreateOption) (created, error) {
	ctx := w.db.Ctx
	return map[string]func(string, ...site.CreateOption) (created, error){
		"object": func(path string, options ...site.CreateOption) (created, error) {
			entry, err := w.Objects.Create(ctx, "FormEntry", path, map[string]any{"title": "a"}, options...)
			return created{entry.ID, entry.Path, entry.Updated}, err
		},
		"asset": func(path string, options ...site.CreateOption) (created, error) {
			entry, err := w.Assets.Create(ctx, path, []byte("content"), options...)
			return created{entry.ID, entry.Path, entry.Updated}, err
		},
		"document": func(path string, options ...site.CreateOption) (created, error) {
			entry, err := w.Documents.Create(ctx, "site/documents/default.html", path, map[string]any{"seo_title": "a"}, options...)
			return created{entry.ID, entry.Path, entry.Updated}, err
		},
	}
}

func TestPageCreateRules(t *testing.T) {
	writers := newPageWriters(t)
	if _, err := writers.pages.CreateSystemDocument(writers.db.Ctx, core.NewDocument{Key: "area", Type: core.DocumentTypeDocument}); err != nil {
		t.Fatal(err)
	}
	for kind, create := range writers.creators() {
		t.Run(kind, func(t *testing.T) {
			first, err := create("/area/entry")
			if err != nil || first.path != "/area/entry" || first.updated {
				t.Fatalf("create = %+v, %v", first, err)
			}
			// Default: a taken path is an error that names it.
			_, err = create("/area/entry")
			if !errors.Is(err, site.ErrKeyExists) || !errors.Is(err, core.ErrConflict) || !strings.Contains(err.Error(), "/area/entry") {
				t.Fatalf("taken path: %v", err)
			}
			for _, want := range []string{"/area/entry-2", "/area/entry-3"} {
				if next, err := create("/area/entry", site.UniqueKey()); err != nil || next.path != want {
					t.Fatalf("unique = %+v, %v, want %s", next, err, want)
				}
			}
			if again, err := create("/area/entry", site.Update()); err != nil || again != (created{first.id, first.path, true}) {
				t.Fatalf("update = %+v, %v", again, err)
			}
			if fresh, err := create("/area/other", site.Update()); err != nil || fresh.updated || fresh.path != "/area/other" {
				t.Fatalf("update without an entry = %+v, %v", fresh, err)
			}
			if _, err := create("/area/entry", site.UniqueKey(), site.Update()); err == nil {
				t.Fatal("UniqueKey and Update accepted together")
			}
			for _, path := range []string{"", "/", "entry", "/area/"} {
				if _, err := create(path); err == nil {
					t.Fatalf("path %q accepted", path)
				}
			}
		})
	}
}

// Several visitors at the same moment: no error and no lost entry.
func TestPageCreateAtTheSameMoment(t *testing.T) {
	writers := newPageWriters(t)
	if _, err := writers.pages.CreateSystemDocument(writers.db.Ctx, core.NewDocument{Key: "new", Type: core.DocumentTypeDocument}); err != nil {
		t.Fatal(err)
	}
	for kind, create := range writers.creators() {
		t.Run(kind, func(t *testing.T) {
			const visitors = 12
			run := func(path string, option site.CreateOption) ([]created, error) {
				entries, failures := make([]created, visitors), make([]error, visitors)
				var group sync.WaitGroup
				for i := range visitors {
					group.Go(func() { entries[i], failures[i] = create(path, option) })
				}
				group.Wait()
				return entries, errors.Join(failures...)
			}
			entries, err := run("/new/entry", site.UniqueKey())
			paths, want := []string{}, []string{"/new/entry"}
			for i, entry := range entries {
				paths = append(paths, entry.path)
				if i > 0 {
					want = append(want, fmt.Sprintf("/new/entry-%d", i+1))
				}
			}
			slices.Sort(paths)
			slices.Sort(want)
			if err != nil || !slices.Equal(paths, want) {
				t.Fatalf("unique: %v, %v", paths, err)
			}
			entries, err = run("/new/shared", site.Update())
			fresh := 0
			for _, entry := range entries {
				if !entry.updated {
					fresh++
				}
				if entry.id != entries[0].id {
					t.Fatalf("different entries: %+v", entries)
				}
			}
			if err != nil || fresh != 1 {
				t.Fatalf("update: %d created, %v", fresh, err)
			}
		})
	}
}

func TestPageNamesWithoutLimit(t *testing.T) {
	writers := newPageWriters(t)
	ctx := writers.db.Ctx
	exec := func(query string) {
		t.Helper()
		if _, err := writers.db.Pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO assets (filename, path, type)
		SELECT name, '/' || name, 'document' FROM (SELECT 'cv.pdf' AS name UNION ALL SELECT 'cv-' || n || '.pdf' FROM generate_series(2, 600) AS n
		UNION ALL VALUES ('cv-1.pdf'), ('cv-0700.pdf'), ('cv-draft.pdf'), ('cv-601.txt'), ('cv-.pdf'), ('photo_x.jpg')) AS names`)
	for name, want := range map[string]string{"/cv.pdf": "/cv-601.pdf", "/cv.txt": "/cv.txt", "/photo%x.jpg": "/photo%x.jpg", "/README": "/README"} {
		content := []byte("text")
		if strings.HasSuffix(name, ".pdf") {
			content = []byte("%PDF-1.4\n%%EOF")
		}
		if strings.HasSuffix(name, ".jpg") {
			continue // the name alone is checked by the query below
		}
		if entry, err := writers.Assets.Create(ctx, name, content, site.UniqueKey()); err != nil || entry.Path != want {
			t.Fatalf("%s = %+v, %v, want %s", name, entry, err, want)
		}
	}
	if number, err := store.NewAssets(writers.db.Pool, writers.db.Queries()).FreeFilenameNumber(ctx, nil, "photo%x", ".jpg"); err != nil || number != 1 {
		t.Fatalf("wildcard name = %d, %v", number, err)
	}

	news, err := writers.pages.CreateSystemDocument(ctx, core.NewDocument{Key: "news", Type: core.DocumentTypeDocument})
	if err != nil {
		t.Fatal(err)
	}
	exec(fmt.Sprintf(`INSERT INTO documents (site_id, parent_id, key, path, type)
		SELECT %d, %d, name, '/news/' || name, 'document' FROM (SELECT 'entry' AS name UNION ALL SELECT 'entry-' || n FROM generate_series(2, 600) AS n) AS names`, news.SiteID, news.ID))
	if entry, err := writers.Documents.Create(ctx, "site/documents/default.html", "/news/entry", nil, site.UniqueKey()); err != nil || entry.Path != "/news/entry-601" {
		t.Fatalf("document = %+v, %v", entry, err)
	}
}

func TestPageObjectUpdateAndReplace(t *testing.T) {
	writers := newPageWriters(t)
	ctx, objects := writers.db.Ctx, writers.Objects
	entry, err := objects.Create(ctx, "FormEntry", "/a/entry", map[string]any{"title": "a", "score": 5}, site.Published())
	if err != nil {
		t.Fatal(err)
	}
	working := func() map[string]any {
		t.Helper()
		object, err := service.LoadFlowObject(ctx, writers.service, entry.ID)
		if err != nil || object == nil {
			t.Fatalf("load: %v, %v", object, err)
		}
		return object.Data
	}
	if err := objects.Update(ctx, entry.ID, map[string]any{"title": "b"}); err != nil {
		t.Fatal(err)
	}
	if data := working(); data["title"] != "b" || fmt.Sprint(data["score"]) != "5" {
		t.Fatalf("update = %v", data)
	}
	if live, err := objects.ByID(ctx, entry.ID); err != nil || live.Data["title"] != "a" {
		t.Fatalf("live before publish = %v, %v", live, err)
	}
	if again, err := objects.Create(ctx, "FormEntry", "/a/entry", map[string]any{"title": "c"}, site.Update(), site.Published()); err != nil || !again.Updated {
		t.Fatalf("create with Update = %+v, %v", again, err)
	}
	if live, err := objects.ByID(ctx, entry.ID); err != nil || live.Data["title"] != "c" || fmt.Sprint(live.Data["score"]) != "5" {
		t.Fatalf("live = %v, %v", live, err)
	}
	if err := objects.Replace(ctx, entry.ID, map[string]any{"title": "d"}); err != nil {
		t.Fatal(err)
	}
	if data := working(); data["title"] != "d" || data["score"] != nil {
		t.Fatalf("replace = %v", data)
	}
	// A folder with the name is not an object to update.
	if _, err := objects.Create(ctx, "FormEntry", "/a", map[string]any{"title": "x"}, site.Update()); err == nil {
		t.Fatal("folder updated as object")
	}
	if err := objects.Delete(ctx, entry.ID); err != nil {
		t.Fatal(err)
	}
	if err := objects.Update(ctx, entry.ID, map[string]any{"title": "x"}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("update after delete: %v", err)
	}
}

func TestPageAssetUpdateReplaceDelete(t *testing.T) {
	writers := newPageWriters(t)
	ctx, assets := writers.db.Ctx, writers.Assets
	entry, err := assets.Create(ctx, "/files/note.txt", []byte("one"))
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []map[string]any{
		{"title": "Notiz", "copyright": "TonkaGo"},
		{"alt": "Text", "copyright": nil},
		{"title": map[string]any{"de": "Notiz", "en": "Note"}},
		{"title": "Neu"},
	} {
		if err := assets.Update(ctx, entry.ID, change); err != nil {
			t.Fatal(err)
		}
	}
	stored, err := assets.ByPath(ctx, "/files/note.txt")
	if err != nil || stored == nil {
		t.Fatalf("by path = %v, %v", stored, err)
	}
	if raw, _ := json.Marshal(stored.Metadata); string(raw) != `{"alt":{"de":"Text"},"title":{"de":"Neu","en":"Note"}}` {
		t.Fatalf("metadata = %s", raw)
	}
	if err := assets.Replace(ctx, entry.ID, []byte("two, longer")); err != nil {
		t.Fatal(err)
	}
	var size, versions int64
	if err := writers.db.Pool.QueryRow(ctx, `SELECT size_bytes, (SELECT count(*) FROM asset_versions WHERE asset_id = a.id) FROM assets a WHERE id = $1`, entry.ID).Scan(&size, &versions); err != nil || size != 11 || versions != 6 {
		t.Fatalf("size = %d, versions = %d, %v", size, versions, err)
	}
	if _, err := assets.Create(ctx, "/files/shell.php", []byte("<?php")); err == nil {
		t.Fatal("executable file accepted")
	}
	folder, err := assets.ByPath(ctx, "/files")
	if err != nil {
		t.Fatal(err)
	}
	if err := assets.Delete(ctx, folder.ID); err == nil {
		t.Fatal("folder with files deleted")
	}
	for _, id := range []int64{entry.ID, folder.ID} {
		if err := assets.Delete(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if gone, err := assets.ByPath(ctx, "/files"); err != nil || gone != nil {
		t.Fatalf("after delete = %v, %v", gone, err)
	}
}

func TestPageDocumentUpdatePublishDelete(t *testing.T) {
	writers := newPageWriters(t)
	ctx, documents := writers.db.Ctx, writers.Documents
	const template = "site/documents/default.html"
	area, err := writers.pages.CreateSystemDocument(ctx, core.NewDocument{Key: "news", Type: core.DocumentTypeDocument})
	if err != nil {
		t.Fatal(err)
	}
	file, err := writers.Assets.Create(ctx, "/note.txt", []byte("one"))
	if err != nil {
		t.Fatal(err)
	}
	entry, err := documents.Create(ctx, template, "/news/entry", map[string]any{
		"seo_title": "Titel", "nav_name": "Nav", "nav_hidden": true,
		"editables": map[string]any{
			"headline": "<b>plain</b>",
			"body":     site.HTML(`<p>Text</p><script>alert(1)</script>`),
			"photo":    site.Editable{Type: "image", Data: map[string]any{"asset_id": file.ID}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := documents.ByPath(ctx, "/news/entry")
	if err != nil || stored == nil || stored.Published || stored.Template != template {
		t.Fatalf("stored = %+v, %v", stored, err)
	}
	editables := func(list func(context.Context, int64) ([]core.DocumentEditable, error)) map[string]string {
		t.Helper()
		rows, err := list(ctx, entry.ID)
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]string{}
		for _, row := range rows {
			var compact bytes.Buffer
			if err := json.Compact(&compact, row.Data); err != nil {
				t.Fatal(err)
			}
			found[row.Name] = row.Type + " " + compact.String()
		}
		return found
	}
	repository := store.NewDocuments(writers.db.Pool, writers.db.Queries())
	draft := editables(repository.ListEditablesDraft)
	if len(draft) != 3 || !strings.HasPrefix(draft["headline"], "input ") || !strings.HasPrefix(draft["body"], "wysiwyg ") || strings.Contains(draft["body"], "script") {
		t.Fatalf("draft = %v", draft)
	}
	if err := documents.Publish(ctx, entry.ID); err != nil {
		t.Fatal(err)
	}

	// Only the given parts change; a text keeps the type of its editable and
	// is still sanitized there.
	if err := documents.Update(ctx, entry.ID, map[string]any{
		"nav_name":  "Neu",
		"editables": map[string]any{"body": `<p>Neu</p><script>alert(2)</script>`, "headline": nil},
	}); err != nil {
		t.Fatal(err)
	}
	page, err := repository.Get(ctx, entry.ID)
	if err != nil || page.SeoTitle != "Titel" || page.NavName != "Neu" || !page.NavHidden {
		t.Fatalf("settings = %+v, %v", page, err)
	}
	if live := editables(repository.ListEditablesLive); !strings.Contains(live["body"], "Text") {
		t.Fatalf("live before publish = %v", live)
	}
	if err := documents.Publish(ctx, entry.ID); err != nil {
		t.Fatal(err)
	}
	live := editables(repository.ListEditablesLive)
	if len(live) != 2 || !strings.HasPrefix(live["body"], "wysiwyg ") || !strings.Contains(live["body"], "Neu") || strings.Contains(live["body"], "script") {
		t.Fatalf("live = %v", live)
	}

	for name, data := range map[string]map[string]any{
		"unknown field": {"title": "x"}, "wrong type": {"nav_hidden": "yes"}, "wrong editable": {"editables": map[string]any{"a": 5}},
	} {
		if _, err := documents.Create(ctx, template, "/news/bad", data); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	if _, err := documents.Create(ctx, template, "/missing/entry", nil); err == nil {
		t.Fatal("missing parent page accepted")
	}
	if _, err := documents.Create(ctx, "site/documents/other.html", "/news/entry", nil, site.Update()); err == nil {
		t.Fatal("page with another template updated")
	}

	// A page with subpages and a file in use stay.
	if err := documents.Delete(ctx, area.ID); err == nil {
		t.Fatal("page with subpages deleted")
	}
	if err := writers.Assets.Delete(ctx, file.ID); err == nil {
		t.Fatal("file in use deleted")
	}
	if err := documents.Delete(ctx, entry.ID); err != nil {
		t.Fatal(err)
	}
	if err := writers.Assets.Delete(ctx, file.ID); err != nil {
		t.Fatalf("unused file: %v", err)
	}
}

// A preview reads content but leaves nothing behind.
func TestPageContentReadOnly(t *testing.T) {
	writers := newPageWriters(t)
	ctx := writers.db.Ctx
	entry, err := writers.Objects.Create(ctx, "FormEntry", "/entry", map[string]any{"title": "a"}, site.Published())
	if err != nil {
		t.Fatal(err)
	}
	file, err := writers.Assets.Create(ctx, "/note.txt", []byte("one"))
	if err != nil {
		t.Fatal(err)
	}
	content := writers.ReadOnly()
	if object, err := content.Objects.ByID(ctx, entry.ID); err != nil || object == nil {
		t.Fatalf("read object = %v, %v", object, err)
	}
	if asset, err := content.Assets.ByPath(ctx, "/note.txt"); err != nil || asset == nil {
		t.Fatalf("read asset = %v, %v", asset, err)
	}
	if _, err := content.Documents.ByPath(ctx, "/missing"); err != nil {
		t.Fatal(err)
	}
	_, createObject := content.Objects.Create(ctx, "FormEntry", "/other", nil)
	_, ensureFolder := content.Objects.EnsureFolder(ctx, "/folder")
	_, createAsset := content.Assets.Create(ctx, "/other.txt", []byte("x"))
	_, createDocument := content.Documents.Create(ctx, "site/documents/default.html", "/other", nil)
	for i, err := range []error{
		createObject, ensureFolder, createAsset, createDocument,
		content.Objects.Update(ctx, entry.ID, nil), content.Objects.Replace(ctx, entry.ID, nil), content.Objects.Delete(ctx, entry.ID),
		content.Objects.Publish(ctx, entry.ID), content.Objects.Unpublish(ctx, entry.ID),
		content.Assets.Update(ctx, file.ID, nil), content.Assets.Replace(ctx, file.ID, nil), content.Assets.Delete(ctx, file.ID),
		content.Documents.Update(ctx, 1, nil), content.Documents.Delete(ctx, 1), content.Documents.Publish(ctx, 1), content.Documents.Unpublish(ctx, 1),
	} {
		if !errors.Is(err, site.ErrReadOnly) {
			t.Errorf("change %d = %v", i, err)
		}
	}
}
