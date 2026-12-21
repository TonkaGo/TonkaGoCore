package tonkago

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/storage"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestRecycleRestoreOriginalLocation(t *testing.T) {
	db := dbtest.New(t)
	q := db.Queries()
	a := store.NewAssets(db.Pool, q)
	disk, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	state := &service.AppState{Documents: service.NewDocumentService(store.NewDocuments(db.Pool, q), store.NewVersions(q)), Assets: service.NewAssetService(a, a, disk), Objects: service.NewObjectService(store.NewObjects(db.Pool, q), store.NewVersions(q), store.NewObjectClasses(q))}
	ctx := db.Ctx
	u, err := service.NewAuthService(store.NewUsers(q), store.NewAccess(q)).CreateUser(ctx, "admin", "admin@example.org", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	access := core.UserAccess{IsAdmin: true, UserID: u.ID}
	old := int64(99999)
	doc := core.Document{SiteID: 1, ParentID: &old, Key: "child", Path: "/parent/child", Type: "folder"}
	payload := func(v any) string {
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	asset := core.Asset{ParentID: &old, Filename: "child", Path: doc.Path, Type: "folder"}
	obj := core.Object{ParentID: &old, Key: "child", Path: doc.Path, Type: "folder"}
	cases := []func() (string, error){
		func() (string, error) { return restoreDocument(ctx, state, payload(doc), u.ID) },
		func() (string, error) { return restoreAsset(ctx, state, payload(asset), u.ID) },
		func() (string, error) { return restoreObject(ctx, state, payload(obj), u.ID) },
	}
	for i, restore := range cases {
		if _, err := restore(); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("missing parent %d: %v", i, err)
		}
	}
	if _, err := state.Documents.Create(ctx, access, u.ID, core.NewDocument{Key: "parent", Type: "folder", SiteID: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := state.Assets.CreateFolder(ctx, access, u.ID, nil, "parent"); err != nil {
		t.Fatal(err)
	}
	if _, err := state.Objects.CreateFolder(ctx, access, u.ID, nil, "parent", 0); err != nil {
		t.Fatal(err)
	}
	wrong := struct {
		core.Document
		BoundaryID int64
	}{doc, 99999}
	if _, err := restoreDocument(ctx, state, payload(wrong), u.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("changed site: %v", err)
	}
	for i, restore := range cases {
		if path, err := restore(); err != nil || path != doc.Path {
			t.Fatalf("restore %d: %s %v", i, path, err)
		}
	}
}

type restoreController struct{}

func (restoreController) HasControllerKey(_, key string) bool { return key == "external.page" }

func TestRecycleDocumentContent(t *testing.T) {
	db := dbtest.New(t)
	q := db.Queries()
	a := store.NewAssets(db.Pool, q)
	disk, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	state := &service.AppState{Documents: service.NewDocumentService(store.NewDocuments(db.Pool, q), store.NewVersions(q)), Assets: service.NewAssetService(a, a, disk), Objects: service.NewObjectService(store.NewObjects(db.Pool, q), store.NewVersions(q), store.NewObjectClasses(q))}
	ctx := db.Ctx
	u, err := service.NewAuthService(store.NewUsers(q), store.NewAccess(q)).CreateUser(ctx, "admin", "admin@example.org", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	access := core.UserAccess{IsAdmin: true, UserID: u.ID}

	docs := state.Documents
	docs.EnableRecycleBin()
	docs.SetControllerKeyValidator(restoreController{})
	state.ElementExtras = service.NewElementExtrasService(store.NewElementExtras(q, store.NewDocuments(db.Pool, q), a, nil), nil)
	docs.SetExtrasCleanup(state.ElementExtras.CleanupElement)
	bin := store.NewRecycleBin(q)
	recycle := service.NewRecycleBinService(bin, map[string]service.ElementRestorer{
		core.ElementKindDocument: func(ctx context.Context, _, _, payload string, userID int64) (string, error) {
			return restoreDocument(ctx, state, payload, userID)
		},
	})
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	create := func(key, language string) core.Document {
		d, e := docs.Create(ctx, access, u.ID, core.NewDocument{SiteID: 1, Key: key, Type: "document", Language: language, Template: "site/documents/example.html"})
		check(e)
		return d
	}
	_, err = db.Pool.Exec(ctx, "INSERT INTO languages (code,name,is_default,active) VALUES ('en','English',false,true) ON CONFLICT DO NOTHING")
	check(err)
	page := create("content", "en")
	sibling := create("inhalt", "de")
	page.NavName = "Navigation"
	page.Controller = "external.page"
	page.SeoDescription = "Description without title"
	_, err = docs.UpdateSettings(ctx, access, page.ID, page)
	check(err)
	check(docs.LinkTranslation(ctx, access, sibling.ID, page.ID))
	check(state.ElementExtras.SetProperty(ctx, access, "document", page.ID, page.Path, core.ElementProperty{Key: "theme", Type: "text", Data: "blue", Inheritable: true}))
	live := []core.DocumentEditable{{Name: "title", Type: "core/input", Data: json.RawMessage(`"published"`)}}
	_, err = docs.Publish(ctx, access, u.ID, page.ID, live)
	check(err)
	draft := []core.DocumentEditable{{Name: "body", Type: "core/area", Data: json.RawMessage(`[{"type":"external/hero","id":"a","settings":{"title":"draft"}}]`)}}
	draft = append(draft, core.DocumentEditable{Name: "related", Type: "core/relation", Data: json.RawMessage(fmt.Sprintf(`{"value":{"type":"document","id":%d}}`, sibling.ID))})
	_, err = docs.SaveEditables(ctx, access, u.ID, page.ID, draft)
	check(err)
	if err = docs.Delete(ctx, access.WithUserID(9999999), page.ID); err == nil {
		t.Fatal("invalid snapshot author accepted")
	}
	before, err := docs.GetByPath(ctx, access, page.Path)
	check(err)
	if before == nil || before.ID != page.ID {
		t.Fatal("deletion not rolled back")
	}
	check(docs.Delete(ctx, access, page.ID))
	entries, err := bin.List(ctx)
	check(err)
	if len(entries) != 1 {
		t.Fatal(entries)
	}
	id := entries[0].ID
	docs.SetControllerKeyValidator(nil)
	if _, err = recycle.Restore(ctx, access, id); err == nil {
		t.Fatal("missing controller accepted")
	}
	partial, err := docs.GetByPath(ctx, access, page.Path)
	check(err)
	if partial != nil {
		t.Fatal("failed restore left a document")
	}
	docs.SetControllerKeyValidator(restoreController{})
	_, err = recycle.Restore(ctx, access, id)
	check(err)
	result, err := docs.GetByPath(ctx, access, page.Path)
	check(err)
	other, err := docs.Get(ctx, access, sibling.ID)
	check(err)
	if result == nil || result.Published || result.ID != page.ID || result.Template != page.Template || result.Controller != page.Controller || result.NavName != page.NavName || result.SeoDescription != page.SeoDescription || result.TranslationGroupID == nil || other.TranslationGroupID == nil || *result.TranslationGroupID != *other.TranslationGroupID {
		t.Fatalf("settings: %+v", result)
	}
	fields, err := docs.WorkingEditables(ctx, access, result.ID)
	check(err)
	if len(fields) == 2 && fields[0].Name == "related" {
		fields[0], fields[1] = fields[1], fields[0]
	}
	if len(fields) != 2 || fields[1].Name != "related" || !strings.Contains(string(fields[1].Data), fmt.Sprint(sibling.ID)) || fields[0].Name != "body" || !strings.Contains(string(fields[0].Data), "external/hero") || !strings.Contains(string(fields[0].Data), "draft") {
		t.Fatalf("fields: %+v", fields)
	}
	props, err := state.ElementExtras.ListProperties(ctx, access, "document", result.ID, result.Path)
	check(err)
	if len(props) != 1 || props[0].Data != "blue" || !props[0].Inheritable {
		t.Fatal(props)
	}
	_, err = docs.Publish(ctx, access, u.ID, result.ID, live)
	check(err)
	check(docs.Delete(ctx, access, result.ID))
	entries, err = bin.List(ctx)
	check(err)
	_, err = recycle.Restore(ctx, access, entries[0].ID)
	check(err)
	result, err = docs.GetByPath(ctx, access, page.Path)
	check(err)
	fields, err = docs.WorkingEditables(ctx, access, result.ID)
	check(err)
	if result.Published || len(fields) != 1 || fields[0].Name != "title" {
		t.Fatal("live fallback missing", fields)
	}
	check(docs.Delete(ctx, access, sibling.ID))
	check(docs.Delete(ctx, access, result.ID))
	next, err := store.NewDocuments(db.Pool, q).NextTranslationGroup(ctx)
	check(err)
	if next <= *other.TranslationGroupID {
		t.Fatal("reused a group from the recycle bin")
	}
}

func TestRecycleReferenceIdentity(t *testing.T) {
	db := dbtest.New(t)
	q := db.Queries()
	a := store.NewAssets(db.Pool, q)
	disk, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	state := &service.AppState{Documents: service.NewDocumentService(store.NewDocuments(db.Pool, q), store.NewVersions(q)), Assets: service.NewAssetService(a, a, disk), Objects: service.NewObjectService(store.NewObjects(db.Pool, q), store.NewVersions(q), store.NewObjectClasses(q))}
	ctx := db.Ctx
	u, err := service.NewAuthService(store.NewUsers(q), store.NewAccess(q)).CreateUser(ctx, "admin", "admin@example.org", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	access := core.UserAccess{IsAdmin: true, UserID: u.ID}

	docs := state.Documents
	docs.EnableRecycleBin()
	docs.SetControllerKeyValidator(restoreController{})
	state.ElementExtras = service.NewElementExtrasService(store.NewElementExtras(q, store.NewDocuments(db.Pool, q), a, nil), nil)
	docs.SetExtrasCleanup(state.ElementExtras.CleanupElement)
	bin := store.NewRecycleBin(q)
	recycle := service.NewRecycleBinService(bin, map[string]service.ElementRestorer{
		core.ElementKindAsset: func(ctx context.Context, _, _, payload string, userID int64) (string, error) {
			return restoreAsset(ctx, state, payload, userID)
		},
		core.ElementKindObject: func(ctx context.Context, _, _, payload string, userID int64) (string, error) {
			return restoreObject(ctx, state, payload, userID)
		},
		core.ElementKindDocument: func(ctx context.Context, _, _, payload string, userID int64) (string, error) {
			return restoreDocument(ctx, state, payload, userID)
		},
	})
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	create := func(key, language string) core.Document {
		d, e := docs.Create(ctx, access, u.ID, core.NewDocument{SiteID: 1, Key: key, Type: "document", Language: language, Template: "site/documents/example.html"})
		check(e)
		return d
	}

	save := func(ctx context.Context, e core.NewRecycleBinEntry) { _, err := bin.Insert(ctx, e); check(err) }
	state.Assets.SetRecycleBin(save)
	state.Objects.SetRecycleBin(save)
	file, err := state.Assets.Upload(ctx, access, u.ID, nil, "example.txt", strings.NewReader("example"))
	check(err)
	classes := store.NewObjectClasses(q)
	class, err := classes.Create(ctx, core.NewObjectClass{Key: "product", Name: "Product", Definition: json.RawMessage(`{"fields":[{"name":"title","type":"input"}]}`)})
	check(err)
	product, err := state.Objects.CreateObject(ctx, access, u.ID, nil, "item", class.Name, map[string]any{"title": "Keep me"}, 0)
	check(err)
	before, err := state.Objects.Get(ctx, access, product.ID)
	check(err)
	if before == nil {
		t.Fatal("missing fixture object")
	}
	docs.SetBrickAssets(state.Assets)
	docs.SetBrickObjects(state.Objects, classes)
	linked := create("linked", "de")
	refs := []core.DocumentEditable{{Name: "items", Type: "core/relations", Data: json.RawMessage(fmt.Sprintf(`{"values":[{"type":"asset","id":%d},{"type":"object","id":%d}]}`, file.ID, product.ID))}}
	_, err = docs.Publish(ctx, access, u.ID, linked.ID, refs)
	check(err)
	check(docs.Delete(ctx, access, linked.ID))
	remaining, err := bin.List(ctx)
	check(err)
	if len(remaining) != 1 || remaining[0].ElementKind != "document" || remaining[0].ElementID != linked.ID {
		t.Fatalf("unexpected recycle entries: %+v", remaining)
	}
	after, err := state.Objects.Get(ctx, access, product.ID)
	check(err)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("linked object changed")
	}
	asset, reader, err := state.Assets.OpenContent(ctx, access, file.ID)
	check(err)
	data, err := io.ReadAll(reader)
	check(err)
	check(reader.Close())
	if asset.ID != file.ID || asset.Checksum != file.Checksum || string(data) != "example" {
		t.Fatal("linked file changed")
	}
	_, err = recycle.Restore(ctx, access, remaining[0].ID)
	check(err)
	obj, err := state.Objects.CreateFolder(ctx, access, u.ID, nil, "products", 0)
	check(err)
	source, target := create("source", "de"), create("target", "de")
	fields := []core.DocumentEditable{
		{Name: "areas:main", Type: "core/area", Data: json.RawMessage(fmt.Sprintf(`{"bricks":[{"type":"external/hero","data":{"asset_id":%d,"folder_id":%d}}]}`, file.ID, obj.ID))},
		{Name: "related", Type: "core/relation", Data: json.RawMessage(fmt.Sprintf(`{"value":{"type":"document","id":%d}}`, target.ID))},
	}
	_, err = docs.SaveEditables(ctx, access, u.ID, source.ID, fields)
	check(err)
	check(docs.Delete(ctx, access, source.ID))
	check(docs.Delete(ctx, access, target.ID))
	check(state.Assets.Delete(ctx, access, file.ID))
	check(state.Objects.Delete(ctx, access, obj.ID))
	entries, err := bin.List(ctx)
	check(err)
	byPath := map[string]int64{}
	for _, e := range entries {
		byPath[e.Path] = e.ID
	}
	restore := func(path string) { t.Helper(); _, err := recycle.Restore(ctx, access, byPath[path]); check(err) }
	// A duplicate snapshot must never win by insertion order.
	dup, err := bin.Get(ctx, byPath[obj.Path])
	check(err)
	extra, err := bin.Insert(ctx, core.NewRecycleBinEntry{ElementKind: dup.ElementKind, ElementID: dup.ElementID, ElementType: dup.ElementType, Path: dup.Path, KeyName: dup.KeyName, Payload: dup.Payload, DeletedBy: u.ID})
	check(err)
	if _, err = recycle.Restore(ctx, access, byPath[obj.Path]); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("ambiguous object: %v", err)
	}
	check(bin.Delete(ctx, extra))
	restore(obj.Path)
	restore(file.Path)
	if _, err = recycle.Restore(ctx, access, byPath[source.Path]); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("missing target: %v", err)
	}
	restore(target.Path)
	restore(source.Path)
	got, err := state.Assets.GetByPath(ctx, access, file.Path)
	check(err)
	folder, err := state.Objects.GetByPath(ctx, access, obj.Path)
	check(err)
	dest, err := docs.GetByPath(ctx, access, target.Path)
	check(err)
	if got == nil || got.ID != file.ID || folder == nil || folder.ID != obj.ID || dest == nil || dest.ID != target.ID {
		t.Fatal("target identity changed")
	}
	saved, err := docs.WorkingEditables(ctx, access, source.ID)
	check(err)
	if len(saved) != 2 {
		t.Fatal(saved)
	}
	for _, field := range saved {
		var a, b any
		index := 0
		if field.Name == "related" {
			index = 1
		}
		check(json.Unmarshal(field.Data, &a))
		check(json.Unmarshal(fields[index].Data, &b))
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("changed reference %v != %v", a, b)
		}
	}
	next := create("next", "de")
	if next.ID <= target.ID {
		t.Fatal("ordinary ID allocation changed")
	}
}
