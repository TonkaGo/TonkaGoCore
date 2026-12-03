package service_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/patina-cms/patina/internal/core"
	"github.com/patina-cms/patina/internal/core/versioning"
	"github.com/patina-cms/patina/internal/service"
	"github.com/patina-cms/patina/internal/store"
	"github.com/patina-cms/patina/internal/store/dbtest"
)

const newsClassDefinition = `{
	"name": "NewsArticle",
	"fields": [
		{ "name": "title", "type": "input", "required": true, "localized": true },
		{ "name": "date", "type": "date", "required": true },
		{ "name": "category", "type": "select", "options": ["Allgemein", "Technik"] },
		{ "name": "related", "type": "relations", "allowed_classes": ["NewsArticle"] }
	]
}`

type fixtures struct {
	db       *dbtest.DB
	classes  *service.ClassService
	objects  *service.ObjectService
	versions *store.Versions
	cleanup  *service.VersionService
	userID   int64
}

func newFixtures(t *testing.T) fixtures {
	t.Helper()
	db := dbtest.New(t)
	queries := db.Queries()
	classes := store.NewObjectClasses(queries)
	objects := store.NewObjects(db.Pool, queries)
	versions := store.NewVersions(queries)
	auth := service.NewAuthService(store.NewUsers(queries), store.NewAccess(queries))

	user, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "s3cret-password", "Editor", false)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return fixtures{
		db:       db,
		classes:  service.NewClassService(classes),
		objects:  service.NewObjectService(objects, versions, classes),
		versions: versions,
		cleanup: service.NewVersionService(versions, service.VersionRetention{
			KeepStepsDocuments: 10, KeepDaysDocuments: 30,
			KeepStepsAssets: 10, KeepDaysAssets: 30,
			KeepStepsObjects: 10, KeepDaysObjects: 30,
		}),
		userID: user.ID,
	}
}

func mustClass(t *testing.T, f fixtures, name, definition string) core.ObjectClass {
	t.Helper()
	class, err := f.classes.Create(t.Context(), name, json.RawMessage(definition))
	if err != nil {
		t.Fatalf("create class %s: %v", name, err)
	}
	return class
}

func mustCreateObject(t *testing.T, f fixtures, key, className string, data string) core.Object {
	t.Helper()
	object, err := f.objects.CreateObject(t.Context(), f.userID, nil, key, className, jsonMap(t, data), 0)
	if err != nil {
		t.Fatalf("create object %s: %v", key, err)
	}
	return object
}

func jsonMap(t *testing.T, raw string) map[string]any {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var value map[string]any
	if err := decoder.Decode(&value); err != nil {
		t.Fatalf("invalid test JSON: %v", err)
	}
	return value
}

func TestClassLifecycle(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()

	class := mustClass(t, f, "NewsArticle", newsClassDefinition)
	if class.ID == 0 || class.Name != "NewsArticle" {
		t.Fatalf("class = %+v", class)
	}

	// The stored definition validates and carries the fields.
	parsed, err := service.ParsedDefinition(class)
	if err != nil {
		t.Fatalf("parse stored definition: %v", err)
	}
	if len(parsed.Fields) != 4 {
		t.Fatalf("fields = %d, want 4", len(parsed.Fields))
	}

	// Invalid definitions are rejected before reaching the database.
	if _, err := f.classes.Create(ctx, "Broken", json.RawMessage(`{"fields": [{"name": "title", "type": "nosuchtype"}]}`)); err == nil {
		t.Fatal("unknown field type must be rejected")
	}
	if _, err := f.classes.Create(ctx, "bad name", json.RawMessage(`{}`)); err == nil {
		t.Fatal("invalid class name must be rejected")
	}

	// Updating keeps validation; deleting an unused class works.
	if _, err := f.classes.Update(ctx, class.ID, json.RawMessage(`{"fields": [{"name": "title", "type": "input"}]}`)); err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, err := f.classes.Update(ctx, class.ID, json.RawMessage(`{"fields": [{"name": "title", "type": "nosuchtype"}]}`)); err == nil {
		t.Fatal("invalid update must be rejected")
	}
	if err := f.classes.Delete(ctx, class.ID); err != nil {
		t.Fatalf("delete unused class: %v", err)
	}
	if err := f.classes.Delete(ctx, class.ID); err == nil {
		t.Fatal("deleting twice must be not found")
	}
}

func TestClassWithObjectsCannotBeDeleted(t *testing.T) {
	f := newFixtures(t)
	mustClass(t, f, "NewsArticle", newsClassDefinition)
	object := mustCreateObject(t, f, "first", "NewsArticle", `{"title": {"de": "Hallo"}, "date": "2026-12-03"}`)

	if err := f.classes.Delete(t.Context(), *object.ClassID); err == nil {
		t.Fatal("deleting a class in use must conflict")
	}
}

func TestCreateObjectWritesFirstVersion(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "NewsArticle", newsClassDefinition)

	object := mustCreateObject(t, f, "hallo", "NewsArticle",
		`{"title": {"de": "Hallo"}, "date": "2026-12-03", "category": "Technik"}`)
	if object.Path != "/hallo" || object.Type != core.ObjectTypeObject || object.Published {
		t.Fatalf("object = %+v", object)
	}

	history, err := f.objects.History(ctx, object.ID)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) != 1 || history[0].Number != 1 || history[0].Kind != versioning.KindSave {
		t.Fatalf("history = %+v", history)
	}
	var snapshot map[string]any
	if err := json.Unmarshal(history[0].Snapshot, &snapshot); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snapshot["date"] != "2026-12-03" {
		t.Fatalf("snapshot = %v", snapshot)
	}

	// Unknown class is refused; validation errors carry field codes.
	if _, err := f.objects.CreateObject(ctx, f.userID, nil, "x", "Missing", jsonMap(t, `{}`), 0); err == nil {
		t.Fatal("unknown class must be refused")
	}
	if _, err := f.objects.CreateObject(ctx, f.userID, nil, "bad", "NewsArticle", jsonMap(t, `{"title": {"de": "Hallo"}, "date": "not-a-date"}`), 0); err == nil {
		t.Fatal("invalid data must be refused")
	}
}

func TestFoldersCarryNoVersions(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()

	folder, err := f.objects.CreateFolder(ctx, f.userID, nil, "news", 0)
	if err != nil {
		t.Fatalf("create folder: %v", err)
	}
	if folder.Type != core.ObjectTypeFolder || folder.Path != "/news" {
		t.Fatalf("folder = %+v", folder)
	}
	history, err := f.objects.History(ctx, folder.ID)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) != 0 {
		t.Fatalf("folders must not be versioned: %+v", history)
	}

	// An object below the folder gets the combined path.
	mustClass(t, f, "NewsArticle", newsClassDefinition)
	child, err := f.objects.CreateObject(ctx, f.userID, &folder.ID, "hallo", "NewsArticle",
		jsonMap(t, `{"title": {"de": "Hallo"}, "date": "2026-12-03"}`), 0)
	if err != nil {
		t.Fatalf("create child: %v", err)
	}
	if child.Path != "/news/hallo" {
		t.Fatalf("child path = %q", child.Path)
	}
}

func TestSaveAndPublishFlow(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "NewsArticle", newsClassDefinition)
	object := mustCreateObject(t, f, "hallo", "NewsArticle",
		`{"title": {"de": "Hallo"}, "date": "2026-12-03"}`)

	// Save on an unpublished object updates the live row and writes a
	// version.
	result, err := f.objects.Save(ctx, f.userID, object.ID,
		jsonMap(t, `{"title": {"de": "Hallo v2"}, "date": "2026-12-03"}`), 1, nil)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if result.Version != 2 || result.SkippedDuplicate {
		t.Fatalf("save result = %+v", result)
	}
	updated, err := f.objects.Get(ctx, object.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	var liveData map[string]any
	if err := json.Unmarshal(updated.Data, &liveData); err != nil {
		t.Fatalf("live data: %v", err)
	}
	if liveData["title"] == nil {
		t.Fatal("live row must carry the saved data while unpublished")
	}

	// A duplicate save writes no new version.
	duplicate, err := f.objects.Save(ctx, f.userID, object.ID,
		jsonMap(t, `{"title": {"de": "Hallo v2"}, "date": "2026-12-03"}`), 2, nil)
	if err != nil {
		t.Fatalf("duplicate save: %v", err)
	}
	if !duplicate.SkippedDuplicate || duplicate.Version != 2 {
		t.Fatalf("duplicate result = %+v", duplicate)
	}

	// Publish takes the newest version live and always writes a publish
	// version.
	published, err := f.objects.Publish(ctx, f.userID, object.ID, 2)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if published.Version != 3 {
		t.Fatalf("publish version = %d, want 3", published.Version)
	}
	live, err := f.objects.Get(ctx, object.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !live.Published {
		t.Fatal("object must be published")
	}

	// A save on the published object leaves the live state untouched.
	if _, err := f.objects.Save(ctx, f.userID, object.ID,
		jsonMap(t, `{"title": {"de": "Entwurf"}, "date": "2026-12-03"}`), 3, nil); err != nil {
		t.Fatalf("save after publish: %v", err)
	}
	live, err = f.objects.Get(ctx, object.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if err := json.Unmarshal(live.Data, &liveData); err != nil {
		t.Fatalf("live data: %v", err)
	}
	if liveData["title"] == nil || strings.Contains(titleOf(liveData), "Entwurf") {
		t.Fatalf("published live data must stay untouched: %v", liveData)
	}

	// Optimistic concurrency: a stale base version conflicts.
	if _, err := f.objects.Save(ctx, f.userID, object.ID,
		jsonMap(t, `{"title": {"de": "x"}, "date": "2026-12-03"}`), 2, nil); err != core.ErrConflict {
		t.Fatalf("stale base = %v, want conflict", err)
	}

	// Unpublish snapshots the live state and takes the element offline.
	unpublished, err := f.objects.Unpublish(ctx, f.userID, object.ID, 4)
	if err != nil {
		t.Fatalf("unpublish: %v", err)
	}
	if unpublished.Version != 5 {
		t.Fatalf("unpublish version = %d, want 5", unpublished.Version)
	}
	live, err = f.objects.Get(ctx, object.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if live.Published {
		t.Fatal("object must be unpublished")
	}
	history, err := f.objects.History(ctx, object.ID)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if history[0].Kind != versioning.KindUnpublish {
		t.Fatalf("newest version kind = %s", history[0].Kind)
	}
}

func titleOf(data map[string]any) string {
	title, ok := data["title"].(map[string]any)
	if !ok {
		return ""
	}
	text, _ := title["de"].(string)
	return text
}

func TestRelationsMirror(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "NewsArticle", newsClassDefinition)
	first := mustCreateObject(t, f, "first", "NewsArticle", `{"title": {"de": "Eins"}, "date": "2026-12-03"}`)
	second := mustCreateObject(t, f, "second", "NewsArticle",
		`{"title": {"de": "Zwei"}, "date": "2026-12-03", "related": [`+
			jsonNumber(first.ID)+`]}`)

	if _, err := f.objects.Save(ctx, f.userID, second.ID,
		jsonMap(t, `{"title": {"de": "Zwei"}, "date": "2026-12-03"}`), 1, nil); err != nil {
		t.Fatalf("save without relations: %v", err)
	}
}

func jsonNumber(value int64) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}

func TestRestoreWithSchemaChange(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	class := mustClass(t, f, "NewsArticle", newsClassDefinition)
	object := mustCreateObject(t, f, "hallo", "NewsArticle",
		`{"title": {"de": "Original"}, "date": "2026-12-03", "category": "Technik"}`)

	// Change the class: category disappears, a checkbox arrives.
	newDefinition := `{
		"name": "NewsArticle",
		"fields": [
			{ "name": "title", "type": "input", "required": true, "localized": true },
			{ "name": "date", "type": "date", "required": true },
			{ "name": "active", "type": "checkbox" }
		]
	}`
	if _, err := f.classes.Update(ctx, class.ID, json.RawMessage(newDefinition)); err != nil {
		t.Fatalf("update class: %v", err)
	}

	// Restoring version 1 drops the removed field, keeps known ones and
	// records restored_from.
	result, err := f.objects.Restore(ctx, f.userID, object.ID, 1)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	history, err := f.objects.History(ctx, object.ID)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if history[0].Number != result.Version || history[0].RestoredFrom == nil || *history[0].RestoredFrom != 1 {
		t.Fatalf("restored version = %+v", history[0])
	}
	var snapshot map[string]any
	if err := json.Unmarshal(history[0].Snapshot, &snapshot); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if _, present := snapshot["category"]; present {
		t.Fatal("removed field must be dropped")
	}
	if snapshot["title"] == nil {
		t.Fatal("known fields must survive")
	}

	// Unknown versions are not found.
	if _, err := f.objects.Restore(ctx, f.userID, object.ID, 99); err == nil {
		t.Fatal("unknown version must be refused")
	}
}

func TestDeleteObjectRemovesVersions(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "NewsArticle", newsClassDefinition)
	object := mustCreateObject(t, f, "hallo", "NewsArticle", `{"title": {"de": "Hallo"}, "date": "2026-12-03"}`)

	if _, err := f.objects.Save(ctx, f.userID, object.ID,
		jsonMap(t, `{"title": {"de": "v2"}, "date": "2026-12-03"}`), 1, nil); err != nil {
		t.Fatalf("save: %v", err)
	}

	// A folder blocks the deletion of its child.
	folder, err := f.objects.CreateFolder(ctx, f.userID, nil, "root", 0)
	if err != nil {
		t.Fatalf("create folder: %v", err)
	}
	if _, err := f.objects.CreateObject(ctx, f.userID, &folder.ID, "child", "NewsArticle",
		jsonMap(t, `{"title": {"de": "x"}, "date": "2026-12-03"}`), 0); err != nil {
		t.Fatalf("create child: %v", err)
	}
	if err := f.objects.Delete(ctx, folder.ID); err == nil {
		t.Fatal("deleting a folder with children must conflict")
	}

	if err := f.objects.Delete(ctx, object.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if found, err := f.objects.Get(ctx, object.ID); err != nil || found != nil {
		t.Fatalf("object after delete = %v, %v", found, err)
	}
	history, err := f.objects.History(ctx, object.ID)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) != 0 {
		t.Fatalf("versions must be gone: %+v", history)
	}
}

func TestCleanupHonoursRetention(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "NewsArticle", newsClassDefinition)
	object := mustCreateObject(t, f, "hallo", "NewsArticle", `{"title": {"de": "Hallo"}, "date": "2026-12-03"}`)

	// Three distinct saves: versions 1 and 2 plus the third; the newest
	// publish protection and keep steps keep recent ones.
	for _, title := range []string{"v2", "v3", "v4"} {
		if _, err := f.objects.Save(ctx, f.userID, object.ID,
			jsonMap(t, `{"title": {"de": "`+title+`"}, "date": "2026-12-03"}`), -1, nil); err != nil {
			t.Fatalf("save %s: %v", title, err)
		}
	}

	// The default retention (10 steps) deletes nothing.
	report, err := f.cleanup.Cleanup(ctx, time.Now().UTC(), false)
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if report.VersionsDeleted != 0 || report.ElementsScanned != 1 {
		t.Fatalf("report = %+v", report)
	}

	// A strict retention keeps only the newest steps; keepDays 0 means no
	// day-based protection for versions outside the steps window.
	strict := service.NewVersionService(f.versions, service.VersionRetention{
		KeepStepsObjects: 2, KeepDaysObjects: 0,
	})
	strictReport, err := strict.Cleanup(ctx, time.Now().UTC(), true)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if strictReport.DryRun != true || len(strictReport.Deleted) != 2 {
		t.Fatalf("dry run report = %+v", strictReport)
	}
	kept, err := f.objects.History(ctx, object.ID)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(kept) != 4 {
		t.Fatalf("dry run must not delete: %+v", kept)
	}

	// The real run deletes exactly the reported versions.
	strictReport, err = strict.Cleanup(ctx, time.Now().UTC(), false)
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if strictReport.VersionsDeleted != 2 {
		t.Fatalf("deleted = %d, want 2", strictReport.VersionsDeleted)
	}
	kept, err = f.objects.History(ctx, object.ID)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(kept) != 2 || kept[0].Number != 4 || kept[1].Number != 3 {
		t.Fatalf("kept versions = %+v", kept)
	}
}
