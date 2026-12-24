package bundlehost

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestImportObjectChecksThenWrites(t *testing.T) {
	db := dbtest.New(t)
	ctx := db.Ctx
	queries := db.Queries()
	classStore := store.NewObjectClasses(queries)
	classes := service.NewClassServiceWithMigration(classStore, store.NewObjects(db.Pool, queries))
	host := &Host{
		classes: classes,
		objects: service.NewObjectService(store.NewObjects(db.Pool, queries), store.NewVersions(queries), classStore),
		assets:  service.NewAssetService(store.NewAssets(db.Pool, queries), nil, nil),
	}
	host.objects.SetRelationTargets(store.NewAssets(db.Pool, queries), store.NewDocuments(db.Pool, queries))
	if _, err := classes.Create(ctx, core.UserAccess{IsAdmin: true}, "Item", "Item", []byte(`{"fields": [
		{"name": "title", "type": "input", "required": true, "localized": true},
		{"name": "price", "type": "number", "min": 1},
		{"name": "erp", "type": "input", "locked": true},
		{"name": "image", "type": "asset"}
	]}`)); err != nil {
		t.Fatal(err)
	}
	var userID, imageID, hiddenID int64
	for _, insert := range []struct {
		sql    string
		target *int64
	}{
		{`INSERT INTO users (username, email, password_hash, display_name) VALUES ('importer', 'i@example.com', 'x', 'I') RETURNING id`, &userID},
		{`INSERT INTO assets (filename, path, type) VALUES ('a.jpg', '/a.jpg', 'image') RETURNING id`, &imageID},
		{`INSERT INTO assets (filename, path, type) VALUES ('b.jpg', '/hidden/b.jpg', 'image') RETURNING id`, &hiddenID},
	} {
		if err := db.Pool.QueryRow(ctx, insert.sql).Scan(insert.target); err != nil {
			t.Fatal(err)
		}
	}
	all := core.PathRights{List: true, View: true, Create: true, Save: true, Publish: true}
	access := func(objects core.PathRights) bundle.Access {
		return bundleaccess.FromUser(core.UserAccess{UserID: userID, Workspaces: []core.WorkspaceGrant{
			{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/", Rights: objects},
			{RoleID: 1, ElementType: core.ElementAsset, PathPrefix: "/", Rights: all},
			{RoleID: 1, ElementType: core.ElementAsset, PathPrefix: "/hidden", Rights: core.PathRights{}},
		}})
	}
	editor := access(all)
	count := func() (objects, versions int) {
		t.Helper()
		if err := db.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM objects), (SELECT count(*) FROM versions)`).Scan(&objects, &versions); err != nil {
			t.Fatal(err)
		}
		return
	}
	row := func(id int64, publish bool, data map[string]any) bundle.ObjectImport {
		return bundle.ObjectImport{ClassKey: "item", ID: id, Key: "tent", Publish: publish, Data: data}
	}
	german := map[string]any{"title": map[string]any{"de": "Zelt"}, "price": 10, "image": "/a.jpg"}

	// A dry run reports the action and writes nothing.
	if result, err := host.ImportObject(ctx, editor, row(0, true, german), true); err != nil || result.Action != "create" || result.Path != "/tent" {
		t.Fatalf("dry create = %+v, %v", result, err)
	}
	if objects, versions := count(); objects != 0 || versions != 0 {
		t.Fatalf("dry run wrote %d objects, %d versions", objects, versions)
	}
	// Broken publish rules leave no half-imported object behind.
	for _, dryRun := range []bool{true, false} {
		result, err := host.ImportObject(ctx, editor, row(0, true, map[string]any{"price": 0}), dryRun)
		if err == nil || fmt.Sprint(result.Problems["price"], result.Problems["title"]) != "[min] [required]" {
			t.Fatalf("rules, dry %v = %+v, %v", dryRun, result, err)
		}
	}
	for name, attempt := range map[string]struct {
		access bundle.Access
		row    bundle.ObjectImport
		want   error
	}{
		"no create right":  {access(core.PathRights{List: true, View: true, Save: true}), row(0, false, german), core.ErrForbidden},
		"no publish right": {access(core.PathRights{List: true, View: true, Create: true, Save: true}), row(0, true, german), core.ErrForbidden},
		"system":           {bundleaccess.System("x"), row(0, false, german), bundle.ErrNoAccess},
		"locked field":     {editor, row(0, false, map[string]any{"erp": "1"}), core.ErrInvalid},
		"hidden file":      {editor, row(0, false, map[string]any{"image": "/hidden/b.jpg"}), core.ErrNotFound},
		"hidden file id":   {editor, row(0, false, map[string]any{"image": hiddenID}), nil},
		"unknown class":    {editor, bundle.ObjectImport{ClassKey: "nope", Key: "a"}, core.ErrNotFound},
	} {
		for _, dryRun := range []bool{true, false} {
			if _, err := host.ImportObject(ctx, attempt.access, attempt.row, dryRun); err == nil || (attempt.want != nil && !errors.Is(err, attempt.want)) {
				t.Errorf("%s, dry %v: %v", name, dryRun, err)
			}
		}
	}
	if objects, _ := count(); objects != 0 {
		t.Fatalf("refused rows created %d objects", objects)
	}

	created, err := host.ImportObject(ctx, editor, row(0, true, german), false)
	if err != nil || created.ID == 0 {
		t.Fatalf("create = %+v, %v", created, err)
	}
	if _, err := host.ImportObject(ctx, editor, row(0, false, german), true); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("existing key = %v", err)
	}
	_, before := count()
	// The same values, also as text, are no change.
	same := map[string]any{"title": map[string]any{"de": "Zelt"}, "price": "10", "image": imageID}
	if result, err := host.ImportObject(ctx, editor, row(created.ID, true, same), false); err != nil || result.Action != "unchanged" {
		t.Fatalf("same = %+v, %v", result, err)
	}
	english := map[string]any{"title": map[string]any{"en": "Tent"}, "price": 12}
	if result, err := host.ImportObject(ctx, editor, row(created.ID, true, english), true); err != nil || !slices.Equal(result.Changed, []string{"title", "price"}) {
		t.Fatalf("dry update = %+v, %v", result, err)
	}
	if _, after := count(); after != before {
		t.Fatalf("versions %d -> %d without a change", before, after)
	}
	if _, err := host.ImportObject(ctx, editor, row(created.ID, true, english), false); err != nil {
		t.Fatal(err)
	}
	object, err := host.GetObject(ctx, editor, created.ID)
	if err != nil || fmt.Sprint(object.Data["title"], object.Data["price"], object.Published) != "map[de:Zelt en:Tent] 12 true" {
		t.Fatalf("object = %+v, %v", object, err)
	}
	hidden := access(core.PathRights{List: true})
	for _, lookup := range []struct {
		access bundle.Access
		path   string
		want   int64
	}{{editor, "/tent", created.ID}, {editor, "/missing", 0}, {hidden, "/tent", 0}} {
		if id, err := host.ObjectID(ctx, lookup.access, lookup.path); err != nil || id != lookup.want {
			t.Fatalf("ObjectID(%s) = %d, %v, want %d", lookup.path, id, err, lookup.want)
		}
	}
	// Without the view right the object looks missing.
	if _, err := host.ImportObject(ctx, access(core.PathRights{List: true}), row(created.ID, false, english), true); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("hidden object = %v", err)
	}
}

// Bundles store a reference to a document this way, so that every save
// checks the view right of the user and not only the one in the bundle.
func TestDocumentReferenceNeedsViewRight(t *testing.T) {
	db := dbtest.New(t)
	ctx := db.Ctx
	queries := db.Queries()
	classStore := store.NewObjectClasses(queries)
	classes := service.NewClassServiceWithMigration(classStore, store.NewObjects(db.Pool, queries))
	host := &Host{
		classes: classes,
		objects: service.NewObjectService(store.NewObjects(db.Pool, queries), store.NewVersions(queries), classStore),
	}
	host.objects.SetRelationTargets(store.NewAssets(db.Pool, queries), store.NewDocuments(db.Pool, queries))
	if _, err := classes.Create(ctx, core.UserAccess{IsAdmin: true}, "Form", "Form", []byte(`{"fields": [
		{"name": "mail_document", "type": "relations", "allowed": ["document"], "allowed_document_types": ["email"], "max_items": 1}
	]}`)); err != nil {
		t.Fatal(err)
	}
	var userID, siteID int64
	if err := db.Pool.QueryRow(ctx, `INSERT INTO users (username, email, password_hash, display_name) VALUES ('editor', 'e@example.com', 'x', 'E') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(ctx, `SELECT id FROM sites ORDER BY id LIMIT 1`).Scan(&siteID); err != nil {
		t.Fatal(err)
	}
	document := func(path, kind string) (id int64) {
		t.Helper()
		if err := db.Pool.QueryRow(ctx, `INSERT INTO documents (site_id, key, path, type) VALUES ($1, $2, $3, $4) RETURNING id`, siteID, path[1:], path, kind).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	mail, hidden, page := document("/contact-mail", "email"), document("/secret", "email"), document("/about", "document")
	all := core.PathRights{List: true, View: true, Create: true, Save: true, Publish: true}
	editor := bundleaccess.FromUser(core.UserAccess{UserID: userID, Workspaces: []core.WorkspaceGrant{
		{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/", Rights: all},
		{RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/", Rights: all},
		{RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/secret", Rights: core.PathRights{}},
	}})
	save := func(id int64, references ...any) (bundle.ObjectImportResult, error) {
		data := map[string]any{"mail_document": append([]any{}, references...)}
		return host.ImportObject(ctx, editor, bundle.ObjectImport{ClassKey: "form", ID: id, Key: "contact", Publish: true, Data: data}, false)
	}
	reference := func(id int64) map[string]any { return map[string]any{"type": "document", "id": id} }
	created, err := save(0, reference(mail))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := save(created.ID, reference(hidden)); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("hidden document = %v", err)
	}
	for name, id := range map[string]int64{"page": page, "missing": 99999} {
		if _, err := save(created.ID, reference(id)); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s = %v", name, err)
		}
	}
	stored := func() []any {
		t.Helper()
		object, err := host.GetObject(ctx, bundleaccess.System("test"), created.ID)
		if err != nil || object == nil {
			t.Fatal(object, err)
		}
		list, _ := object.Data["mail_document"].([]any)
		return list
	}
	if list := stored(); len(list) != 1 || fmt.Sprint(list[0].(map[string]any)["id"]) != fmt.Sprint(mail) {
		t.Errorf("stored = %v", list)
	}
	if _, err := save(created.ID); err != nil || len(stored()) != 0 {
		t.Errorf("clear = %v, %v", err, stored())
	}
}
