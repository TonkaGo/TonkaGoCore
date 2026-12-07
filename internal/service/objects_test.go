package service_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/core/versioning"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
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
	languages := store.NewLanguages(queries)
	auth := service.NewAuthService(store.NewUsers(queries), store.NewAccess(queries))

	user, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "s3cret-password", "Editor", false)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	objectService := service.NewObjectService(objects, versions, classes)
	objectService.SetDefaultLanguageProvider(languages)
	return fixtures{
		db:       db,
		classes:  service.NewClassServiceWithMigration(classes, objects),
		objects:  objectService,
		versions: versions,
		cleanup: service.NewVersionService(versions, service.VersionRetention{
			KeepStepsDocuments: 10, KeepDaysDocuments: 30,
			KeepStepsAssets: 10, KeepDaysAssets: 30,
			KeepStepsObjects: 10, KeepDaysObjects: 30,
		}),
		userID: user.ID,
	}
}

// adminAccess is the access of an administrator; every right is allowed.
func adminAccess() core.UserAccess {
	return core.UserAccess{IsAdmin: true}
}

// noAccess denies everything (default deny).
func noAccess() core.UserAccess {
	return core.UserAccess{}
}

func TestObjectRightsAreEnforced(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "NewsArticle", newsClassDefinition)
	object := mustCreateObject(t, f, "hallo", "NewsArticle", `{"title": {"de": "Hallo"}, "date": "2026-12-03"}`)

	denied := noAccess()
	if _, err := f.objects.Get(ctx, denied, object.ID); err != core.ErrForbidden {
		t.Fatalf("get denied = %v, want ErrForbidden", err)
	}
	if _, err := f.objects.Save(ctx, denied, f.userID, object.ID,
		jsonMap(t, `{"title": {"de": "x"}, "date": "2026-12-03"}`), 1, nil); err != core.ErrForbidden {
		t.Fatalf("save denied = %v, want ErrForbidden", err)
	}
	if _, err := f.objects.Publish(ctx, denied, f.userID, object.ID, 1); err != core.ErrForbidden {
		t.Fatalf("publish denied = %v, want ErrForbidden", err)
	}
	if err := f.objects.Delete(ctx, denied, object.ID); err != core.ErrForbidden {
		t.Fatalf("delete denied = %v, want ErrForbidden", err)
	}
	if _, err := f.objects.ListRoots(ctx, denied); err != core.ErrForbidden {
		t.Fatalf("list denied = %v, want ErrForbidden", err)
	}
	// A scoped grant allows only the granted path.
	scoped := core.UserAccess{Workspaces: []core.WorkspaceGrant{{
		RoleID:      1,
		ElementType: core.ElementObject,
		PathPrefix:  "/other",
		Rights:      core.RightsAll,
	}}}
	if _, err := f.objects.Get(ctx, scoped, object.ID); err != core.ErrForbidden {
		t.Fatalf("scoped get = %v, want ErrForbidden", err)
	}
}

func mustClass(t *testing.T, f fixtures, name, definition string) core.ObjectClass {
	t.Helper()
	class, err := f.classes.Create(t.Context(), adminAccess(), name, name, json.RawMessage(definition))
	if err != nil {
		t.Fatalf("create class %s: %v", name, err)
	}
	return class
}

func mustCreateObject(t *testing.T, f fixtures, key, className string, data string) core.Object {
	t.Helper()
	object, err := f.objects.CreateObject(t.Context(), adminAccess(), f.userID, nil, key, className, jsonMap(t, data), 0)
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
	if _, err := f.classes.Create(ctx, adminAccess(), "broken", "Broken", json.RawMessage(`{"fields": [{"name": "title", "type": "nosuchtype"}]}`)); err == nil {
		t.Fatal("unknown field type must be rejected")
	}
	if _, err := f.classes.Create(ctx, adminAccess(), "badname", "bad name", json.RawMessage(`{}`)); err == nil {
		t.Fatal("invalid class name must be rejected")
	}
	// Without the classes.manage permission nothing happens.
	if _, err := f.classes.Create(ctx, noAccess(), "denied", "Denied", json.RawMessage(`{}`)); err != core.ErrForbidden {
		t.Fatalf("denied create = %v, want ErrForbidden", err)
	}

	// Updating keeps validation; deleting an unused class works.
	if _, err := f.classes.Update(ctx, adminAccess(), class.ID, json.RawMessage(`{"fields": [{"name": "title", "type": "input"}]}`), true); err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, err := f.classes.Update(ctx, adminAccess(), class.ID, json.RawMessage(`{"fields": [{"name": "title", "type": "nosuchtype"}]}`), false); err == nil {
		t.Fatal("invalid update must be rejected")
	}
	if err := f.classes.Delete(ctx, adminAccess(), class.ID); err != nil {
		t.Fatalf("delete unused class: %v", err)
	}
	if err := f.classes.Delete(ctx, adminAccess(), class.ID); err == nil {
		t.Fatal("deleting twice must be not found")
	}
}

func TestClassWithObjectsCannotBeDeleted(t *testing.T) {
	f := newFixtures(t)
	mustClass(t, f, "NewsArticle", newsClassDefinition)
	object := mustCreateObject(t, f, "first", "NewsArticle", `{"title": {"de": "Hallo"}, "date": "2026-12-03"}`)

	if err := f.classes.Delete(t.Context(), adminAccess(), *object.ClassID); err == nil {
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

	history, err := f.objects.History(ctx, adminAccess(), object.ID)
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
	if _, err := f.objects.CreateObject(ctx, adminAccess(), f.userID, nil, "x", "Missing", jsonMap(t, `{}`), 0); err == nil {
		t.Fatal("unknown class must be refused")
	}
	if _, err := f.objects.CreateObject(ctx, adminAccess(), f.userID, nil, "bad", "NewsArticle", jsonMap(t, `{"title": {"de": "Hallo"}, "date": "not-a-date"}`), 0); err == nil {
		t.Fatal("invalid data must be refused")
	}
}

func TestFoldersCarryNoVersions(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()

	folder, err := f.objects.CreateFolder(ctx, adminAccess(), f.userID, nil, "news", 0)
	if err != nil {
		t.Fatalf("create folder: %v", err)
	}
	if folder.Type != core.ObjectTypeFolder || folder.Path != "/news" {
		t.Fatalf("folder = %+v", folder)
	}
	history, err := f.objects.History(ctx, adminAccess(), folder.ID)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) != 0 {
		t.Fatalf("folders must not be versioned: %+v", history)
	}

	// An object below the folder gets the combined path.
	mustClass(t, f, "NewsArticle", newsClassDefinition)
	child, err := f.objects.CreateObject(ctx, adminAccess(), f.userID, &folder.ID, "hallo", "NewsArticle",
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
	result, err := f.objects.Save(ctx, adminAccess(), f.userID, object.ID,
		jsonMap(t, `{"title": {"de": "Hallo v2"}, "date": "2026-12-03"}`), 1, nil)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if result.Version != 2 || result.SkippedDuplicate {
		t.Fatalf("save result = %+v", result)
	}
	updated, err := f.objects.Get(ctx, adminAccess(), object.ID)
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
	duplicate, err := f.objects.Save(ctx, adminAccess(), f.userID, object.ID,
		jsonMap(t, `{"title": {"de": "Hallo v2"}, "date": "2026-12-03"}`), 2, nil)
	if err != nil {
		t.Fatalf("duplicate save: %v", err)
	}
	if !duplicate.SkippedDuplicate || duplicate.Version != 2 {
		t.Fatalf("duplicate result = %+v", duplicate)
	}

	// Publish takes the newest version live and always writes a publish
	// version.
	published, err := f.objects.Publish(ctx, adminAccess(), f.userID, object.ID, 2)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if published.Version != 3 {
		t.Fatalf("publish version = %d, want 3", published.Version)
	}
	live, err := f.objects.Get(ctx, adminAccess(), object.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !live.Published {
		t.Fatal("object must be published")
	}

	// A save on the published object leaves the live state untouched.
	if _, err := f.objects.Save(ctx, adminAccess(), f.userID, object.ID,
		jsonMap(t, `{"title": {"de": "Entwurf"}, "date": "2026-12-03"}`), 3, nil); err != nil {
		t.Fatalf("save after publish: %v", err)
	}
	live, err = f.objects.Get(ctx, adminAccess(), object.ID)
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
	if _, err := f.objects.Save(ctx, adminAccess(), f.userID, object.ID,
		jsonMap(t, `{"title": {"de": "x"}, "date": "2026-12-03"}`), 2, nil); err != core.ErrConflict {
		t.Fatalf("stale base = %v, want conflict", err)
	}

	// Unpublish snapshots the live state and takes the element offline.
	unpublished, err := f.objects.Unpublish(ctx, adminAccess(), f.userID, object.ID, 4)
	if err != nil {
		t.Fatalf("unpublish: %v", err)
	}
	if unpublished.Version != 5 {
		t.Fatalf("unpublish version = %d, want 5", unpublished.Version)
	}
	live, err = f.objects.Get(ctx, adminAccess(), object.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if live.Published {
		t.Fatal("object must be unpublished")
	}
	history, err := f.objects.History(ctx, adminAccess(), object.ID)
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

	if _, err := f.objects.Save(ctx, adminAccess(), f.userID, second.ID,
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
	if _, err := f.classes.Update(ctx, adminAccess(), class.ID, json.RawMessage(newDefinition), true); err != nil {
		t.Fatalf("update class: %v", err)
	}

	// Restoring version 1 drops the removed field, keeps known ones and
	// records restored_from.
	result, err := f.objects.Restore(ctx, adminAccess(), f.userID, object.ID, 1)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	history, err := f.objects.History(ctx, adminAccess(), object.ID)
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
	if _, err := f.objects.Restore(ctx, adminAccess(), f.userID, object.ID, 99); err == nil {
		t.Fatal("unknown version must be refused")
	}
}

func TestLocalizedFieldsMigrationUsesConfiguredDefaultAndRestoresHistory(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	languages := store.NewLanguages(f.db.Queries())
	fr, err := languages.Insert(ctx, store.Language{Code: "fr", Name: "Français", Active: true})
	if err != nil {
		t.Fatalf("insert language: %v", err)
	}
	if err := languages.ClearDefault(ctx, fr.Code); err != nil {
		t.Fatalf("clear default language: %v", err)
	}
	fr.IsDefault = true
	if _, err := languages.Update(ctx, fr); err != nil {
		t.Fatalf("set default language: %v", err)
	}

	class := mustClass(t, f, "LocalizedExample", `{
		"fields": [{"name": "title", "type": "input"}],
		"layout": [{"type": "field", "field": "title"}]
	}`)
	object := mustCreateObject(t, f, "localized", "LocalizedExample", `{"title": "Bonjour"}`)
	localizedDefinition := json.RawMessage(`{
		"fields": [{"name": "title", "type": "input"}],
		"layout": [{"type": "localizedfields", "children": [
			{"type": "field", "field": "title"}
		]}]
	}`)
	if _, err := f.classes.Update(ctx, adminAccess(), class.ID, localizedDefinition, false); err != nil {
		t.Fatalf("localize class field: %v", err)
	}

	assertTitleValue := func(want any) {
		t.Helper()
		current, err := f.objects.Get(ctx, adminAccess(), object.ID)
		if err != nil {
			t.Fatalf("get object: %v", err)
		}
		var data map[string]any
		if err := json.Unmarshal(current.Data, &data); err != nil {
			t.Fatalf("decode object data: %v", err)
		}
		if got := data["title"]; !reflect.DeepEqual(got, want) {
			t.Fatalf("title data = %#v, want %#v", got, want)
		}
	}
	assertTitleValue(map[string]any{"fr": "Bonjour"})

	restored, err := f.objects.Restore(ctx, adminAccess(), f.userID, object.ID, 1)
	if err != nil {
		t.Fatalf("restore pre-localization version: %v", err)
	}
	assertTitleValue(map[string]any{"fr": "Bonjour"})

	translated, err := f.objects.Save(ctx, adminAccess(), f.userID, object.ID,
		jsonMap(t, `{"title": {"fr": "Bonjour", "en": "Hello"}}`), restored.Version, nil)
	if err != nil {
		t.Fatalf("save translations: %v", err)
	}
	flatDefinition := json.RawMessage(`{
		"fields": [{"name": "title", "type": "input"}],
		"layout": [{"type": "field", "field": "title"}]
	}`)
	if _, err := f.classes.Update(ctx, adminAccess(), class.ID, flatDefinition, false); err == nil {
		t.Fatal("flattening translations should require confirmation")
	} else if _, ok := err.(*service.DataLossWarning); !ok {
		t.Fatalf("flattening error = %T (%v), want DataLossWarning", err, err)
	}
	if _, err := f.classes.Update(ctx, adminAccess(), class.ID, flatDefinition, true); err != nil {
		t.Fatalf("flatten class field: %v", err)
	}
	assertTitleValue("Bonjour")

	if _, err := f.objects.Restore(ctx, adminAccess(), f.userID, object.ID, translated.Version); err != nil {
		t.Fatalf("restore localized version into flat field: %v", err)
	}
	assertTitleValue("Bonjour")
}

func TestLocalizedSelectToMultiselectMigrationPreservesEachLanguage(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	class := mustClass(t, f, "LocalizedOptions", `{
		"fields": [{"name": "categories", "type": "select", "options": ["A", "B"], "localized": true}]
	}`)
	object := mustCreateObject(t, f, "options", "LocalizedOptions",
		`{"categories": {"de": "A", "en": "B"}}`)
	definition := json.RawMessage(`{
		"fields": [{"name": "categories", "type": "multiselect", "options": ["A", "B"], "localized": true}]
	}`)
	if _, err := f.classes.Update(ctx, adminAccess(), class.ID, definition, false); err != nil {
		t.Fatalf("update class field type: %v", err)
	}

	current, err := f.objects.Get(ctx, adminAccess(), object.ID)
	if err != nil {
		t.Fatalf("get migrated object: %v", err)
	}
	var data map[string]any
	if err := json.Unmarshal(current.Data, &data); err != nil {
		t.Fatalf("decode object data: %v", err)
	}
	want := map[string]any{
		"de": []any{"A"},
		"en": []any{"B"},
	}
	if got := data["categories"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("localized categories = %#v, want %#v", got, want)
	}
}

func TestDeleteObjectRemovesVersions(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "NewsArticle", newsClassDefinition)
	object := mustCreateObject(t, f, "hallo", "NewsArticle", `{"title": {"de": "Hallo"}, "date": "2026-12-03"}`)

	if _, err := f.objects.Save(ctx, adminAccess(), f.userID, object.ID,
		jsonMap(t, `{"title": {"de": "v2"}, "date": "2026-12-03"}`), 1, nil); err != nil {
		t.Fatalf("save: %v", err)
	}

	// A folder blocks the deletion of its child.
	folder, err := f.objects.CreateFolder(ctx, adminAccess(), f.userID, nil, "root", 0)
	if err != nil {
		t.Fatalf("create folder: %v", err)
	}
	if _, err := f.objects.CreateObject(ctx, adminAccess(), f.userID, &folder.ID, "child", "NewsArticle",
		jsonMap(t, `{"title": {"de": "x"}, "date": "2026-12-03"}`), 0); err != nil {
		t.Fatalf("create child: %v", err)
	}
	if err := f.objects.Delete(ctx, adminAccess(), folder.ID); err == nil {
		t.Fatal("deleting a folder with children must conflict")
	}

	if err := f.objects.Delete(ctx, adminAccess(), object.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if found, err := f.objects.Get(ctx, adminAccess(), object.ID); err != nil || found != nil {
		t.Fatalf("object after delete = %v, %v", found, err)
	}
	// History requires the object; after deletion it reports not found
	// (the versions were deleted with it).
	if _, err := f.objects.History(ctx, adminAccess(), object.ID); err != core.ErrNotFound {
		t.Fatalf("history after delete = %v, want ErrNotFound", err)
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
		if _, err := f.objects.Save(ctx, adminAccess(), f.userID, object.ID,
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
	kept, err := f.objects.History(ctx, adminAccess(), object.ID)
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
	kept, err = f.objects.History(ctx, adminAccess(), object.ID)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(kept) != 2 || kept[0].Number != 4 || kept[1].Number != 3 {
		t.Fatalf("kept versions = %+v", kept)
	}
}
