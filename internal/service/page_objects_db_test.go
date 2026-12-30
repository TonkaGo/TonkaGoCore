package service_test

import (
	"context"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
	"github.com/TonkaGo/TonkaGoCore/site"
)

const formClassDefinition = `{
	"name": "FormEntry",
	"fields": [
		{ "name": "title", "type": "input", "required": true },
		{ "name": "score", "type": "number" },
		{ "name": "topic", "type": "select", "options": ["a", "b"] }
	]
}`

func newFormFixtures(t *testing.T) (*dbtest.DB, *service.ObjectService) {
	t.Helper()
	db := dbtest.New(t)
	queries := db.Queries()
	classes := store.NewObjectClasses(queries)
	objects := store.NewObjects(db.Pool, queries)
	versions := store.NewVersions(queries)
	languages := store.NewLanguages(queries)
	objectService := service.NewObjectService(objects, versions, classes)
	objectService.SetDefaultLanguageProvider(languages)
	objectService.SetRelationTargets(store.NewAssets(db.Pool, queries), store.NewDocuments(db.Pool, queries))
	recycle := store.NewRecycleBin(queries)
	objectService.SetRecycleBin(func(ctx context.Context, entry core.NewRecycleBinEntry) { _, _ = recycle.Insert(ctx, entry) })
	return db, objectService
}

func mustFormClass(t *testing.T, db *dbtest.DB, definition string) {
	t.Helper()
	if _, err := db.Pool.Exec(db.Ctx,
		`INSERT INTO object_classes (key, name, definition) VALUES ('FormEntry', 'FormEntry', $1)`, definition); err != nil {
		t.Fatalf("create class: %v", err)
	}
}

func TestEnsureSystemFolderByPath(t *testing.T) {
	db, objects := newFormFixtures(t)
	mustFormClass(t, db, formClassDefinition)
	ctx := db.Ctx

	first, err := objects.EnsureSystemFolderByPath(ctx, "/umfragen/tourismus")
	if err != nil {
		t.Fatalf("ensure folder: %v", err)
	}
	if first.Path != "/umfragen/tourismus" || first.Type != core.ObjectTypeFolder {
		t.Fatalf("folder = %+v", first)
	}
	// A second call reuses the existing folders (idempotent).
	again, err := objects.EnsureSystemFolderByPath(ctx, "/umfragen/tourismus")
	if err != nil {
		t.Fatalf("ensure folder again: %v", err)
	}
	if again.ID != first.ID {
		t.Fatalf("folder id = %d, want %d", again.ID, first.ID)
	}
	// The /umfragen level exists as its own folder.
	if _, err := objects.GetByPath(ctx, adminAccess(), "/umfragen"); err != nil {
		t.Fatalf("parent folder missing: %v", err)
	}
	// An existing object at the path blocks the folder creation.
	seed, err := objects.CreateSystemObject(ctx, nil, "entry", "FormEntry",
		map[string]any{"title": "x"}, 0)
	if err != nil {
		t.Fatalf("seed object: %v", err)
	}
	if _, err := objects.EnsureSystemFolderByPath(ctx, "/entry/deep"); err == nil {
		t.Fatalf("ensure folder over object succeeded")
	}
	_ = seed
	// Relative paths and empty paths are rejected.
	if _, err := objects.EnsureSystemFolderByPath(ctx, "relative"); err == nil {
		t.Fatalf("relative path accepted")
	}
	if _, err := objects.EnsureSystemFolderByPath(ctx, "/   "); err == nil {
		t.Fatalf("blank path accepted")
	}
}

func TestUniqueSystemKey(t *testing.T) {
	db, objects := newFormFixtures(t)
	mustFormClass(t, db, formClassDefinition)
	ctx := db.Ctx

	key, err := objects.UniqueSystemKey(ctx, nil, " Kontakt Anfrage ")
	if err != nil {
		t.Fatalf("unique key: %v", err)
	}
	if key != "Kontakt-Anfrage" {
		t.Fatalf("sanitized key = %q", key)
	}
	// Collisions among existing siblings append -2.
	if _, err := objects.CreateSystemObject(ctx, nil, "Kontakt-Anfrage", "FormEntry",
		map[string]any{"title": "a"}, 0); err != nil {
		t.Fatalf("seed object: %v", err)
	}
	second, err := objects.UniqueSystemKey(ctx, nil, "Kontakt-Anfrage")
	if err != nil {
		t.Fatalf("unique key second: %v", err)
	}
	if second != "Kontakt-Anfrage-2" {
		t.Fatalf("second key = %q", second)
	}
	// Different parent trees are independent.
	folder, err := objects.EnsureSystemFolderByPath(ctx, "/umfragen")
	if err != nil {
		t.Fatalf("folder: %v", err)
	}
	other, err := objects.UniqueSystemKey(ctx, &folder.ID, "Kontakt-Anfrage")
	if err != nil {
		t.Fatalf("unique key other: %v", err)
	}
	if other != "Kontakt-Anfrage" {
		t.Fatalf("other key = %q, want the untouched base", other)
	}
	// Empty bases are invalid.
	if _, err := objects.UniqueSystemKey(ctx, nil, "  /  "); err == nil {
		t.Fatalf("empty base accepted")
	}
}

// The number has no upper limit, fills gaps and only counts suffixes that
// the function hands out itself.
func TestUniqueSystemKeyWithoutLimit(t *testing.T) {
	db, objects := newFormFixtures(t)
	ctx := db.Ctx
	folder, err := objects.EnsureSystemFolderByPath(ctx, "/inquiries")
	if err != nil {
		t.Fatalf("folder: %v", err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("prepare siblings: %v", err)
		}
	}
	add := func(key string) {
		t.Helper()
		exec(`INSERT INTO objects (parent_id, key, path, type) VALUES ($1, $2, '/inquiries/' || $2, 'folder')`, folder.ID, key)
	}
	expect := func(base, want string) {
		t.Helper()
		key, err := objects.UniqueSystemKey(ctx, &folder.ID, base)
		if err != nil || key != want {
			t.Fatalf("unique key of %q = %q, %v, want %q", base, key, err, want)
		}
	}

	// Look-alikes never count: another base, a text, leading zeros, -1.
	for _, key := range []string{"inquiry-1", "inquiry-007", "inquiry-draft", "inquiry-2-3", "inquiryx-2", "inquiry-99999999999999999999"} {
		add(key)
	}
	expect("inquiry", "inquiry")
	add("inquiry")
	expect("inquiry", "inquiry-2")

	exec(`INSERT INTO objects (parent_id, key, path, type)
		SELECT $1, 'inquiry-' || n, '/inquiries/inquiry-' || n, 'folder' FROM generate_series(2, 5000) AS n`, folder.ID)
	expect("inquiry", "inquiry-5001")
	exec(`DELETE FROM objects WHERE parent_id = $1 AND key = 'inquiry-42'`, folder.ID)
	expect("inquiry", "inquiry-42")

	// Wildcards and multi-byte letters of a base are plain text.
	add("a_b%")
	add("axbc-2")
	expect("a_b%", "a_b%-2")
	add("grösse")
	add("grösse-2")
	expect("grösse", "grösse-3")
}

func TestPageFormObjectsLifecycle(t *testing.T) {
	db, objects := newFormFixtures(t)
	mustFormClass(t, db, formClassDefinition)
	ctx := db.Ctx
	forms := service.NewPageObjects(objects, "")

	// Create (unpublished): validated, invisible for template reads.
	created, err := forms.Create(ctx, "FormEntry", "/entry-1", map[string]any{"title": "Erste Einsendung", "score": "5"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if found, err := forms.ByID(ctx, created.ID); err != nil || found != nil {
		t.Fatalf("template reader sees an unpublished object: %v, %v", found, err)
	}
	if err := forms.Publish(ctx, created.ID); err != nil {
		t.Fatalf("publish: %v", err)
	}
	published, err := forms.ByID(ctx, created.ID)
	if err != nil || published == nil {
		t.Fatalf("by id after publish: %v, %v", published, err)
	}

	// Update on a published object writes a version but keeps the live
	// content until the next publish.
	if err := forms.Update(ctx, created.ID,
		map[string]any{"title": "Geändert"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	still, err := forms.ByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("by id after update: %v", err)
	}
	if still.Data["title"] != "Erste Einsendung" {
		t.Fatalf("live data changed: %v", still.Data)
	}
	if err := forms.Publish(ctx, created.ID); err != nil {
		t.Fatalf("publish after update: %v", err)
	}
	changed, err := forms.ByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("by id after publish: %v", err)
	}
	if changed.Data["title"] != "Geändert" {
		t.Fatalf("publish did not go live: %v", changed.Data)
	}

	// Replace drops the fields left out: a missing required field stays a
	// draft write (accepted), but publishing that state is rejected.
	if err := forms.Replace(ctx, created.ID,
		map[string]any{"score": "1"}); err != nil {
		t.Fatalf("update without required field rejected: %v", err)
	}
	if err := forms.Publish(ctx, created.ID); err == nil {
		t.Fatalf("publish without required field accepted")
	}
	// Restore the complete working state for the steps below.
	if err := forms.Update(ctx, created.ID,
		map[string]any{"title": "Geändert"}); err != nil {
		t.Fatalf("restore complete update: %v", err)
	}
	// Update validation: invalid select option is rejected.
	if err := forms.Update(ctx, created.ID,
		map[string]any{"title": "x", "topic": "invalid"}); err == nil {
		t.Fatalf("update with invalid option accepted")
	}

	// Go numbers and values decoded without UseNumber are accepted: a
	// controller reads an object, changes one field and writes it back.
	for _, score := range []any{7, int64(7), float64(7)} {
		if err := forms.Update(ctx, created.ID, map[string]any{"title": "Geändert", "score": score}); err != nil {
			t.Fatalf("update with %T: %v", score, err)
		}
	}

	// Unpublish takes the object offline.
	if err := forms.Unpublish(ctx, created.ID); err != nil {
		t.Fatalf("unpublish: %v", err)
	}
	if found, err := forms.ByID(ctx, created.ID); err != nil || found != nil {
		t.Fatalf("template reader sees an unpublished object: %v, %v", found, err)
	}
	if err := forms.Unpublish(ctx, created.ID); err == nil {
		t.Fatalf("unpublish of an unpublished object succeeded")
	}

	// Create with Published goes live right away.
	direct, err := forms.Create(ctx, "FormEntry", "/entry-2", map[string]any{"title": "Direkt veröffentlicht"}, site.Published())
	if err != nil {
		t.Fatalf("create published: %v", err)
	}
	if _, err := forms.ByID(ctx, direct.ID); err != nil {
		t.Fatalf("published object invisible: %v", err)
	}

	// Delete moves the object to the recycle bin.
	if err := forms.Delete(ctx, created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := forms.Delete(ctx, created.ID); err == nil {
		t.Fatalf("second delete succeeded")
	}
	var recycled int
	if err := db.Pool.QueryRow(ctx, `SELECT count(*) FROM recycle_bin WHERE key_name = 'entry-1'`).Scan(&recycled); err != nil {
		t.Fatalf("recycle bin query: %v", err)
	}
	if recycled != 1 {
		t.Fatalf("recycle bin entries = %d, want 1", recycled)
	}
}
