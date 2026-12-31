package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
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

	user, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "Korrekt-Pferd-42-Batterie!", "Editor", false)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	objectService := service.NewObjectService(objects, versions, classes)
	objectService.SetDefaultLanguageProvider(languages)
	objectService.SetRelationTargets(store.NewAssets(db.Pool, queries), store.NewDocuments(db.Pool, queries))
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

func TestClassInheritanceOptionSurvivesLegacyUpdates(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	class := mustClass(t, f, "Product", `{"fields":[],"allow_inheritance":true}`)
	updated, err := f.classes.Update(ctx, adminAccess(), class.ID, json.RawMessage(`{"fields":[]}`), false)
	if err != nil {
		t.Fatal(err)
	}
	definition, err := service.ParsedDefinition(updated)
	if err != nil || !definition.AllowInheritance {
		t.Fatalf("legacy update lost inheritance setting: %+v, %v", definition, err)
	}
	updated, err = f.classes.Update(ctx, adminAccess(), class.ID, json.RawMessage(`{"fields":[],"allow_inheritance":false}`), false)
	if err != nil {
		t.Fatal(err)
	}
	definition, err = service.ParsedDefinition(updated)
	if err != nil || definition.AllowInheritance {
		t.Fatalf("explicit disable failed: %+v, %v", definition, err)
	}
}

func TestObjectRightsAreEnforced(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "NewsArticle", newsClassDefinition)
	object := mustCreateObject(t, f, "hallo", "NewsArticle", `{"title": {"de": "Hallo"}, "date": "2026-12-03"}`)

	denied := noAccess()
	if _, err := f.objects.Get(ctx, denied, object.ID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("get denied = %v, want ErrForbidden", err)
	}
	if _, err := f.objects.Save(ctx, denied, f.userID, object.ID,
		jsonMap(t, `{"title": {"de": "x"}, "date": "2026-12-03"}`), 1, nil); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("save denied = %v, want ErrForbidden", err)
	}
	if _, err := f.objects.Publish(ctx, denied, f.userID, object.ID, 1); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("publish denied = %v, want ErrForbidden", err)
	}
	if err := f.objects.Delete(ctx, denied, object.ID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("delete denied = %v, want ErrForbidden", err)
	}
	if _, err := f.objects.ListRoots(ctx, denied); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("list denied = %v, want ErrForbidden", err)
	}
	// A scoped grant allows only the granted path.
	scoped := core.UserAccess{Workspaces: []core.WorkspaceGrant{{
		RoleID:      1,
		ElementType: core.ElementObject,
		PathPrefix:  "/other",
		Rights:      core.RightsAll,
	}}}
	if _, err := f.objects.Get(ctx, scoped, object.ID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("scoped get = %v, want ErrForbidden", err)
	}
}

func TestSystemObjectCreationIsValidatedAndAttributed(t *testing.T) {
	f := newFixtures(t)
	mustClass(t, f, "NewsArticle", newsClassDefinition)
	data := jsonMap(t, `{"title":{"de":"Hallo"},"date":"2026-12-03"}`)
	object, err := f.objects.CreateSystemObject(t.Context(), nil, "system-created", "NewsArticle", data, 0)
	if err != nil {
		t.Fatal(err)
	}
	if object.CreatedBy != nil || object.Published {
		t.Fatalf("system object = %+v", object)
	}
	history, err := f.objects.History(t.Context(), adminAccess(), object.ID)
	if err != nil || len(history) != 1 || history[0].UserID != nil || history[0].ActorKind == nil || *history[0].ActorKind != "system" {
		t.Fatalf("system history = %+v, error %v", history, err)
	}
	userObject := mustCreateObject(t, f, "user-created", "NewsArticle", `{"title":{"de":"Hallo"},"date":"2026-12-03"}`)
	userHistory, err := f.objects.History(t.Context(), adminAccess(), userObject.ID)
	if err != nil || len(userHistory) != 1 || userHistory[0].UserID == nil || *userHistory[0].UserID != f.userID || userHistory[0].ActorKind != nil {
		t.Fatalf("user history = %+v, error %v", userHistory, err)
	}
	// Drafts may be incomplete: required fields only gate publishing.
	draft, err := f.objects.CreateSystemObject(t.Context(), nil, "invalid", "NewsArticle", map[string]any{}, 0)
	if err != nil {
		t.Fatalf("incomplete draft rejected: %v", err)
	}
	if draft.Published {
		t.Fatal("incomplete draft must stay unpublished")
	}
	if _, err := f.objects.PublishSystemObject(t.Context(), draft.ID); err == nil {
		t.Fatal("publishing an incomplete draft accepted")
	}
	if _, err := f.objects.CreateSystemObject(t.Context(), nil, "invalid-shape", "NewsArticle", map[string]any{"date": "not-a-date"}, 0); err == nil {
		t.Fatal("invalid field shape accepted for a draft")
	}
	if existing, err := f.objects.ObjectForTemplate(t.Context(), &object.ID, ""); err != nil || existing != nil {
		t.Fatalf("unpublished object visible: %v, %v", existing, err)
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
	if _, err := f.classes.Create(ctx, noAccess(), "denied", "Denied", json.RawMessage(`{}`)); !errors.Is(err, core.ErrForbidden) {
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

func TestDraftMayBeIncompleteUntilPublish(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "NewsArticle", newsClassDefinition)

	// Create + save incomplete drafts: required fields must not block.
	draft, err := f.objects.CreateObject(ctx, adminAccess(), f.userID, nil, "entwurf", "NewsArticle", map[string]any{}, 0)
	if err != nil {
		t.Fatalf("incomplete create rejected: %v", err)
	}
	if draft.Published {
		t.Fatal("draft must start unpublished")
	}
	if _, err := f.objects.Save(ctx, adminAccess(), f.userID, draft.ID, jsonMap(t, `{"title":{"de":"Nur Titel"}}`), 1, nil); err != nil {
		t.Fatalf("incomplete save rejected: %v", err)
	}
	if _, err := f.objects.Patch(ctx, adminAccess(), f.userID, draft.ID, map[string]any{"title": map[string]any{"de": "Neu"}}, 2); err != nil {
		t.Fatalf("incomplete patch rejected: %v", err)
	}
	// Publish enforces required fields (date still missing).
	if _, err := f.objects.Publish(ctx, adminAccess(), f.userID, draft.ID, 3); err == nil {
		t.Fatal("publish accepted missing required date")
	}
	// Shape/type errors still fail already on draft writes.
	if _, err := f.objects.Save(ctx, adminAccess(), f.userID, draft.ID, jsonMap(t, `{"title":{"de":"x"},"date":"kein-datum"}`), 3, nil); err == nil {
		t.Fatal("invalid date accepted for draft")
	}
	// Complete + publish works.
	if _, err := f.objects.Save(ctx, adminAccess(), f.userID, draft.ID, jsonMap(t, `{"title":{"de":"Fertig"},"date":"2026-12-03"}`), 3, nil); err != nil {
		t.Fatalf("complete save: %v", err)
	}
	published, err := f.objects.Publish(ctx, adminAccess(), f.userID, draft.ID, 4)
	if err != nil {
		t.Fatalf("complete publish: %v", err)
	}
	if published.Version != 5 {
		t.Fatalf("publish version = %d, want 5", published.Version)
	}
	live, err := f.objects.Get(ctx, adminAccess(), draft.ID)
	if err != nil || !live.Published {
		t.Fatalf("object not published: %v %+v", err, live)
	}
	// Restore is a draft write too: restoring the incomplete v1 must work.
	if _, err := f.objects.Restore(ctx, adminAccess(), f.userID, draft.ID, 1); err != nil {
		t.Fatalf("restore incomplete snapshot rejected: %v", err)
	}
	// ... but publishing that restored incomplete state must fail again.
	restored, err := f.objects.History(ctx, adminAccess(), draft.ID)
	if err != nil || len(restored) == 0 {
		t.Fatalf("history: %v", err)
	}
	if _, err := f.objects.Publish(ctx, adminAccess(), f.userID, draft.ID, restored[0].Number); err == nil {
		t.Fatal("publish accepted restored incomplete snapshot")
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
		jsonMap(t, `{"title": {"de": "x"}, "date": "2026-12-03"}`), 2, nil); !errors.Is(err, core.ErrConflict) {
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

type testCollectionLookup struct {
	collection store.FieldCollection
}

func (l testCollectionLookup) Get(_ context.Context, key string) (*store.FieldCollection, error) {
	if key != l.collection.Key {
		return nil, nil
	}
	return &l.collection, nil
}

func TestObjectRelationValidation(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "NewsArticle", newsClassDefinition)
	mustClass(t, f, "Other", `{"fields":[]}`)
	mustClass(t, f, "RelationTest", `{"fields":[
		{"name":"single","type":"relation","allowed_classes":["NewsArticle"]},
		{"name":"many","type":"relations"},
		{"name":"localized","type":"relation","localized":true,"allowed_classes":["NewsArticle"]},
		{"name":"items","type":"fieldcollection","options":["test"]},
		{"name":"localized_items","type":"fieldcollection","localized":true,"options":["test"]}
	]}`)
	f.objects.SetCollectionStore(testCollectionLookup{collection: store.FieldCollection{
		Key: "test", Fields: json.RawMessage(`{"fields":[{"name":"link","type":"relation","allowed_classes":["NewsArticle"]}]}`),
	}})
	allowed := mustCreateObject(t, f, "allowed", "NewsArticle", `{"title":{"de":"Allowed"},"date":"2026-12-03"}`)
	other := mustCreateObject(t, f, "other", "Other", `{}`)
	folder, err := f.objects.CreateFolder(ctx, adminAccess(), f.userID, nil, "folder", 0)
	if err != nil {
		t.Fatal(err)
	}
	validID := jsonNumber(allowed.ID)
	cases := []struct {
		name string
		data string
	}{
		{"missing target", `{"single":999999999}`},
		{"disallowed class", `{"single":` + jsonNumber(other.ID) + `}`},
		{"missing unrestricted target", `{"many":[999999999]}`},
		{"folder target", `{"many":[` + jsonNumber(folder.ID) + `]}`},
		{"localized disallowed", `{"localized":{"de":` + validID + `,"en":` + jsonNumber(other.ID) + `}}`},
		{"collection disallowed", `{"items":[{"type":"test","data":{"link":` + jsonNumber(other.ID) + `}}]}`},
		{"localized collection disallowed", `{"localized_items":{"de":[{"type":"test","data":{"link":` + jsonNumber(other.ID) + `}}]}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.objects.CreateObject(ctx, adminAccess(), f.userID, nil, "invalid", "RelationTest", jsonMap(t, tc.data), 0)
			if !errors.Is(err, core.ErrInvalid) {
				t.Fatalf("create error = %v, want ErrInvalid", err)
			}
		})
	}
	object := mustCreateObject(t, f, "valid", "RelationTest",
		`{"single":`+validID+`,"many":[`+validID+`],"localized":{"de":`+validID+`,"en":`+validID+`},"items":[{"type":"test","data":{"link":`+validID+`}}]}`)
	mirrored, err := f.db.Queries().ListRelationsForSource(ctx, sqlc.ListRelationsForSourceParams{
		SourceType: core.RelationTargetObject, SourceID: object.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(mirrored) != 4 {
		t.Fatalf("mirrored relations = %+v, want 4 unique fields", mirrored)
	}
	_, err = f.objects.Save(ctx, adminAccess(), f.userID, object.ID, jsonMap(t, `{"single":`+jsonNumber(other.ID)+`}`), 1, nil)
	if !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("save error = %v, want ErrInvalid", err)
	}
	history, err := f.objects.History(ctx, adminAccess(), object.ID)
	if err != nil || len(history) != 1 {
		t.Fatalf("history after rejected save = %+v, error %v", history, err)
	}
}

func TestMixedRelationsValidateAndMirror(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "Mixed", `{"fields":[
		{"name":"link","type":"relation","allowed":["asset","document"],"allowed_asset_types":["image"],"allowed_document_types":["document"]},
		{"name":"links","type":"relations"},
		{"name":"image","type":"asset","allowed":["image"]},
		{"name":"images","type":"assets","allowed":["image"]}
	]}`)
	assets := store.NewAssets(f.db.Pool, f.db.Queries())
	image, err := assets.Create(ctx, core.NewAsset{Filename: "image", Path: "/image", Type: core.AssetTypeImage, Metadata: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	video, err := assets.Create(ctx, core.NewAsset{Filename: "video", Path: "/video", Type: core.AssetTypeVideo, Metadata: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	docs := service.NewDocumentService(store.NewDocuments(f.db.Pool, f.db.Queries()), f.versions)
	sites, err := docs.ListSites(ctx)
	if err != nil || len(sites) == 0 {
		t.Fatalf("sites: %v", err)
	}
	page := mustDocument(t, docs, sites[0].ID, f.userID, nil, "document", core.DocumentTypeDocument)
	email := mustDocument(t, docs, sites[0].ID, f.userID, nil, "email", core.DocumentTypeEmail)
	ref := func(kind string, id int64) string { return `{"type":"` + kind + `","id":` + jsonNumber(id) + `}` }
	for _, tc := range []struct{ name, value string }{
		{"wrong asset subtype", ref("asset", video.ID)},
		{"wrong document subtype", ref("document", email.ID)},
		{"missing asset", ref("asset", 999999)},
		{"forbidden kind", ref("object", 999999)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.objects.CreateObject(ctx, adminAccess(), f.userID, nil, "bad", "Mixed", jsonMap(t, `{"link":`+tc.value+`}`), 0)
			if !errors.Is(err, core.ErrInvalid) {
				t.Fatalf("error = %v, want ErrInvalid", err)
			}
		})
	}
	_, err = f.objects.CreateObject(ctx, adminAccess(), f.userID, nil, "badasset", "Mixed", jsonMap(t, `{"image":`+jsonNumber(video.ID)+`}`), 0)
	if !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("asset subtype error = %v, want invalid", err)
	}
	data := `{"link":` + ref("asset", image.ID) + `,"links":[` + ref("document", page.ID) + `,` + ref("asset", image.ID) + `],"image":` + jsonNumber(image.ID) + `,"images":[` + jsonNumber(image.ID) + `]}`
	object := mustCreateObject(t, f, "mixed", "Mixed", data)
	checkMirror := func() {
		t.Helper()
		rows, err := f.db.Queries().ListRelationsForSource(ctx, sqlc.ListRelationsForSourceParams{SourceType: core.RelationTargetObject, SourceID: object.ID})
		if err != nil || len(rows) != 5 {
			t.Fatalf("mirror = %+v, error %v", rows, err)
		}
	}
	checkMirror()
	access := core.UserAccess{Workspaces: []core.WorkspaceGrant{{ElementType: core.ElementObject, PathPrefix: "/", Rights: core.RightsAll}}}
	if _, err := f.objects.Save(ctx, access, f.userID, object.ID, jsonMap(t, data), 1, nil); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("save without target view = %v, want forbidden", err)
	}
	if _, err := f.objects.Publish(ctx, adminAccess(), f.userID, object.ID, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}
	checkMirror()
	if _, err := f.objects.Unpublish(ctx, adminAccess(), f.userID, object.ID, 2); err != nil {
		t.Fatalf("unpublish: %v", err)
	}
	checkMirror()
	if _, err := f.objects.Restore(ctx, adminAccess(), f.userID, object.ID, 1); err != nil {
		t.Fatalf("restore: %v", err)
	}
	checkMirror()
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
	} else if warning := (*service.DataLossWarning)(nil); !errors.As(err, &warning) {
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

func TestTextToWysiwygMigrationEscapesStoredMarkup(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	class := mustClass(t, f, "EscapeText", `{
		"fields": [
			{"name": "plain", "type": "textarea"},
			{"name": "local", "type": "textarea", "localized": true}
		]
	}`)
	object := mustCreateObject(t, f, "escape", "EscapeText",
		`{"plain": "<script>a&b</script>", "local": {"de": "<b>\"x\"</b>", "en": "it's"}}`)
	definition := json.RawMessage(`{
		"fields": [
			{"name": "plain", "type": "wysiwyg"},
			{"name": "local", "type": "wysiwyg", "localized": true}
		]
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
	if got := data["plain"]; got != "&lt;script&gt;a&amp;b&lt;/script&gt;" {
		t.Fatalf("plain = %#v", got)
	}
	want := map[string]any{"de": "&lt;b&gt;&quot;x&quot;&lt;/b&gt;", "en": "it&#39;s"}
	if got := data["local"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("local = %#v, want %#v", got, want)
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

	// Deleting a folder removes the whole subtree.
	folder, err := f.objects.CreateFolder(ctx, adminAccess(), f.userID, nil, "root", 0)
	if err != nil {
		t.Fatalf("create folder: %v", err)
	}
	child, err := f.objects.CreateObject(ctx, adminAccess(), f.userID, &folder.ID, "child", "NewsArticle",
		jsonMap(t, `{"title": {"de": "x"}, "date": "2026-12-03"}`), 0)
	if err != nil {
		t.Fatalf("create child: %v", err)
	}
	if err := f.objects.Delete(ctx, adminAccess(), folder.ID); err != nil {
		t.Fatalf("delete folder subtree: %v", err)
	}
	if found, err := f.objects.Get(ctx, adminAccess(), child.ID); err != nil || found != nil {
		t.Fatalf("child after subtree delete = %v, %v", found, err)
	}
	if _, err := f.objects.History(ctx, adminAccess(), child.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("child history after subtree delete = %v, want ErrNotFound", err)
	}

	if err := f.objects.Delete(ctx, adminAccess(), object.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if found, err := f.objects.Get(ctx, adminAccess(), object.ID); err != nil || found != nil {
		t.Fatalf("object after delete = %v, %v", found, err)
	}
	// History requires the object; after deletion it reports not found
	// (the versions were deleted with it).
	if _, err := f.objects.History(ctx, adminAccess(), object.ID); !errors.Is(err, core.ErrNotFound) {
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

func TestEffectiveWorkingDataInheritance(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	class := mustClass(t, f, "Product", `{"fields":[
		{"name":"title","type":"input","required":true,"localized":true},
		{"name":"size","type":"input"}
	]}`)
	parent := mustCreateObject(t, f, "coat", "Product", `{"title":{"de":"Mantel","en":"Coat"},"size":"M"}`)
	if _, err := f.objects.Publish(ctx, adminAccess(), f.userID, parent.ID, 1); err != nil {
		t.Fatal(err)
	}

	if _, err := f.objects.Save(ctx, adminAccess(), f.userID, parent.ID, jsonMap(t, `{"title":{"de":"Jacke","en":"Jacket"},"size":"M"}`), 2, nil); err != nil {
		t.Fatal(err)
	}
	repo := store.NewObjects(f.db.Pool, f.db.Queries())
	child, err := repo.Create(ctx, core.Object{
		Key: "large", Path: "/coat/large", Type: core.ObjectTypeObject,
		ParentID: &parent.ID, ClassID: &class.ID, InheritParent: true,
		Data: json.RawMessage(`{"size":"L"}`),
	}, core.ObjectVersionCommand{})
	if err != nil {
		t.Fatal(err)
	}
	grandchild, err := repo.Create(ctx, core.Object{
		Key: "blue", Path: "/coat/large/blue", Type: core.ObjectTypeObject,
		ParentID: &child.ID, ClassID: &class.ID, InheritParent: true,
		Data: json.RawMessage(`{"title":{"de":""}}`),
	}, core.ObjectVersionCommand{})
	if err != nil {
		t.Fatal(err)
	}
	chain, err := repo.InheritanceChain(ctx, grandchild.ID)
	if err != nil || len(chain) != 3 {
		t.Fatalf("inheritance chain = %#v, %v", chain, err)
	}
	if string(chain[2].Object.Data) == string(chain[2].WorkingSnapshot) {
		t.Fatal("published data and newer working snapshot must remain distinct")
	}
	state, err := f.objects.InheritedWorkingState(ctx, adminAccess(), grandchild.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"title": map[string]any{"de": "", "en": "Jacket"}, "size": "L"}
	if !reflect.DeepEqual(state.EffectiveData, want) {
		t.Fatalf("effective working data = %#v, want %#v", state.EffectiveData, want)
	}
	if !reflect.DeepEqual(state.Overrides, map[string]any{"title": map[string]any{"de": ""}}) {
		t.Fatalf("working overrides = %#v", state.Overrides)
	}
	if _, err := f.objects.UpdateSystemObject(ctx, grandchild.ID, map[string]any{"size": "XL"}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("system update must not overwrite inherited data: %v", err)
	}
	if _, err := f.objects.PublishSystemObject(ctx, grandchild.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("system publish must not bypass inheritance: %v", err)
	}
	if _, err := f.objects.Move(ctx, adminAccess(), grandchild.ID, nil); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("move must not silently change the inheritance parent: %v", err)
	}

	childOnly := core.UserAccess{Workspaces: []core.WorkspaceGrant{{
		RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/coat/large", Rights: core.RightsAll,
	}}}
	if _, err := f.objects.InheritedWorkingState(ctx, childOnly, grandchild.ID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("ancestor access must be checked: %v", err)
	}
	if _, err := f.objects.InheritedWorkingState(ctx, adminAccess(), -1); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing object: %v", err)
	}
	folder, err := f.objects.CreateFolder(ctx, adminAccess(), f.userID, nil, "folder", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.objects.InheritedWorkingState(ctx, adminAccess(), folder.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("folder has no working object data: %v", err)
	}
	otherClass := mustClass(t, f, "OtherProduct", `{"fields":[]}`)
	wrongClass, err := repo.Create(ctx, core.Object{
		Key: "other", Path: "/coat/other", Type: core.ObjectTypeObject,
		ParentID: &parent.ID, ClassID: &otherClass.ID, InheritParent: true,
		Data: json.RawMessage(`{}`),
	}, core.ObjectVersionCommand{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.objects.InheritedWorkingState(ctx, adminAccess(), wrongClass.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("different parent class: %v", err)
	}
	if _, err := f.db.Pool.Exec(ctx, "UPDATE objects SET parent_id = $1, inherit_parent = true WHERE id = $2", grandchild.ID, parent.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.objects.InheritedWorkingState(ctx, adminAccess(), grandchild.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("inheritance cycle: %v", err)
	}
}

func TestGridLinkedOrder(t *testing.T) {
	f := newFixtures(t)
	mustClass(t, f, "GridLink", `{"fields":[{"name":"title","type":"input"}]}`)
	a := mustCreateObject(t, f, "a", "GridLink", `{"title":"match"}`)
	roots, err := f.objects.ListRoots(t.Context(), adminAccess())
	if err != nil || len(roots) != 1 || roots[0].TreeClassName == nil || *roots[0].TreeClassName != "GridLink" || roots[0].TreeClassKey == nil || *roots[0].TreeClassKey != "gridlink" {
		t.Fatalf("tree labels %+v %v", roots, err)
	}
	b := mustCreateObject(t, f, "b", "GridLink", `{"title":"match"}`)
	deps := service.NewDependenciesService(store.NewDependencies(f.db.Queries(), nil, nil, nil))
	deps.SetObjectService(f.objects)
	if _, err := f.db.Pool.Exec(t.Context(), `INSERT INTO relations(source_type,source_id,field_name,target_type,target_id) VALUES('document',1,'link','object',$1)`, a.ID); err != nil {
		t.Fatal(err)
	}
	for dir, id := range map[string]int64{"asc": b.ID, "desc": a.ID} {
		got, e := f.objects.GridForStudio(t.Context(), adminAccess(), core.ObjectGridFilter{Order: "grid_linked " + dir, Query: "match", PerPage: 1})
		if e != nil || len(got.Items) != 1 || got.Items[0].ID != id || got.Items[0].Linked == nil || *got.Items[0].Linked != (id == a.ID) {
			t.Fatalf("%s %+v %v", dir, got, e)
		}
	}
}

// A draft follows the class: a removed field must not block it, a renamed one
// keeps the value of the draft.
func TestDraftFollowsRemovedAndRenamedFields(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	class := mustClass(t, f, "Changing", `{"fields": [{"name": "title", "type": "input"}, {"name": "old", "type": "input"}]}`)
	object := mustCreateObject(t, f, "changing", "Changing", `{"title": "A", "old": "live"}`)
	update := func(definition string) {
		t.Helper()
		if _, err := f.classes.Update(ctx, adminAccess(), class.ID, json.RawMessage(definition), true); err != nil {
			t.Fatalf("update class: %v", err)
		}
	}
	save := func(data string) {
		t.Helper()
		if _, err := f.objects.Save(ctx, adminAccess(), f.userID, object.ID, jsonMap(t, data), -1, nil); err != nil {
			t.Fatalf("save: %v", err)
		}
	}
	publish := func() map[string]any {
		t.Helper()
		if _, err := f.objects.Publish(ctx, adminAccess(), f.userID, object.ID, -1); err != nil {
			t.Fatalf("publish: %v", err)
		}
		current, err := f.objects.Get(ctx, adminAccess(), object.ID)
		if err != nil {
			t.Fatal(err)
		}
		return jsonMap(t, string(current.Data))
	}

	save(`{"title": "A", "old": "draft"}`)
	update(`{"fields": [{"name": "title", "type": "input"}, {"name": "fresh", "type": "input"}]}`)
	if data := publish(); data["fresh"] != "draft" {
		t.Fatalf("after the rename = %v, want the value of the draft", data)
	}

	save(`{"title": "B", "fresh": "gone"}`)
	update(`{"fields": [{"name": "title", "type": "input"}]}`)
	row := service.ObjectRow{ID: object.ID, Data: map[string]any{"title": "C"}}
	if _, err := f.objects.ImportObjectRow(ctx, adminAccess(), f.userID, class.Key, row, false); err != nil {
		t.Errorf("import: %v", err)
	}
	if _, err := f.objects.Patch(ctx, adminAccess(), f.userID, object.ID, map[string]any{"fresh": "x"}, -1); err == nil {
		t.Error("a patch with an unknown field was accepted")
	}

	// The same content as before the removal is a change, not a repetition.
	save(`{"title": "D"}`)
	update(`{"fields": [{"name": "title", "type": "input"}, {"name": "again", "type": "input"}]}`)
	save(`{"title": "D", "again": "x"}`)
	update(`{"fields": [{"name": "title", "type": "input"}]}`)
	update(`{"fields": [{"name": "title", "type": "input"}, {"name": "again", "type": "input"}]}`)
	save(`{"title": "D", "again": "x"}`)
	if data := publish(); data["again"] != "x" {
		t.Errorf("after adding the field again = %v", data)
	}
}

func TestSelectToMultiselectKeepsTheValue(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	class := mustClass(t, f, "Options", `{"fields": [{"name": "category", "type": "select", "options": ["A", "B"]}]}`)
	object := mustCreateObject(t, f, "options", "Options", `{"category": "A"}`)
	if _, err := f.classes.Update(ctx, adminAccess(), class.ID, json.RawMessage(`{"fields": [{"name": "category", "type": "multiselect", "options": ["A", "B"]}]}`), true); err != nil {
		t.Fatalf("update class: %v", err)
	}
	current, err := f.objects.Get(ctx, adminAccess(), object.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := jsonMap(t, string(current.Data))["category"]; !reflect.DeepEqual(got, []any{"A"}) {
		t.Errorf("category = %#v", got)
	}
}
