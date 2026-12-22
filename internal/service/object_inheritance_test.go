package service

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestCreateInheritedObject(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	classes := store.NewObjectClasses(db.Queries())
	objects := store.NewObjects(db.Pool, db.Queries())
	versions := store.NewVersions(db.Queries())
	service := NewObjectService(objects, versions, classes)
	auth := NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(ctx, "creator", "creator@example.com", "Korrekt-Pferd-42-Batterie!", "Creator", true)
	if err != nil {
		t.Fatal(err)
	}
	class, err := classes.Create(ctx, core.NewObjectClass{
		Key: "product", Name: "Product",
		Definition: json.RawMessage(`{"allow_inheritance":true,"fields":[{"name":"title","type":"input","required":true,"localized":true},{"name":"size","type":"number"}]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	access := core.UserAccess{IsAdmin: true}
	parent, err := service.CreateObject(ctx, access, user.ID, nil, "coat", class.Name,
		map[string]any{"title": map[string]any{"de": "Mantel", "en": "Coat"}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	child, err := service.createInheritedObject(ctx, access, &user.ID, parent.ID, "large",
		map[string]any{"title": map[string]any{"de": ""}, "size": json.Number("0")}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !child.InheritParent || child.Published || child.ParentID == nil || *child.ParentID != parent.ID {
		t.Fatalf("created child = %+v", child)
	}
	working, err := service.InheritedWorkingState(ctx, access, child.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"title": map[string]any{"de": "", "en": "Coat"}, "size": json.Number("0")}
	if !reflect.DeepEqual(working.EffectiveData, want) ||
		!reflect.DeepEqual(working.Overrides, map[string]any{"title": map[string]any{"de": ""}, "size": json.Number("0")}) ||
		working.BaseVersion != 1 {
		t.Fatalf("created working state = %+v", working)
	}
	overrides := map[string]any{"title": map[string]any{"en": ""}, "size": nil}
	saved, err := service.saveInheritedObject(ctx, access, user.ID, child.ID, overrides, 1, nil)
	if err != nil || saved.Version != 2 || saved.SkippedDuplicate {
		t.Fatalf("save overrides = %+v, %v", saved, err)
	}
	if _, err := service.saveInheritedObject(ctx, access, user.ID, child.ID, overrides, 1, nil); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("stale base version = %v", err)
	}
	if _, err := service.Save(ctx, access, user.ID, parent.ID,
		map[string]any{"title": map[string]any{"de": "Jacke", "en": "Coat"}}, 1, nil); err != nil {
		t.Fatal(err)
	}
	saved, err = service.saveInheritedObject(ctx, access, user.ID, child.ID, overrides, 2, nil)
	if err != nil || !saved.SkippedDuplicate || saved.Version != 2 {
		t.Fatalf("unchanged overrides after parent save = %+v, %v", saved, err)
	}
	working, err = service.InheritedWorkingState(ctx, access, child.ID)
	want = map[string]any{"title": map[string]any{"de": "Jacke", "en": ""}, "size": nil}
	if err != nil || !reflect.DeepEqual(working.EffectiveData, want) || !reflect.DeepEqual(working.Overrides, overrides) {
		t.Fatalf("saved working state = %+v, %v", working, err)
	}
	if _, err := service.publishInheritedObject(ctx, access, user.ID, child.ID, 2); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("publish with unpublished parent = %v", err)
	}
	if _, err := service.Publish(ctx, access, user.ID, parent.ID, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Save(ctx, access, user.ID, parent.ID,
		map[string]any{"title": map[string]any{"de": "Nur Entwurf", "en": "Draft"}}, 3, nil); err != nil {
		t.Fatal(err)
	}
	published, err := service.publishInheritedObject(ctx, access, user.ID, child.ID, 2)
	if err != nil || published.Version != 3 {
		t.Fatalf("publish inherited child = %+v, %v", published, err)
	}
	public, err := service.ObjectForTemplate(ctx, &child.ID, "")
	if err != nil || public == nil {
		t.Fatalf("published child = %+v, %v", public, err)
	}
	var live map[string]any
	if err := json.Unmarshal(public.Data, &live); err != nil || !reflect.DeepEqual(live, want) {
		t.Fatalf("published child leaked parent draft: %#v, %v", live, err)
	}
	if _, err := service.Unpublish(ctx, access, user.ID, parent.ID, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := service.publishInheritedObject(ctx, access, user.ID, child.ID, 3); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("republish with unpublished parent = %v", err)
	}
	unpublished, err := service.unpublishInheritedObject(ctx, access, user.ID, child.ID, 3)
	if err != nil || unpublished.Version != 4 {
		t.Fatalf("unpublish inherited child = %+v, %v", unpublished, err)
	}
	restored, err := service.restoreInheritedObject(ctx, access, user.ID, child.ID, 1)
	if err != nil || restored.Version != 5 {
		t.Fatalf("restore inherited overrides = %+v, %v", restored, err)
	}
	working, err = service.InheritedWorkingState(ctx, access, child.ID)
	want = map[string]any{"title": map[string]any{"de": "", "en": "Coat"}, "size": json.Number("0")}
	if err != nil || !reflect.DeepEqual(working.EffectiveData, want) ||
		!reflect.DeepEqual(working.Overrides, map[string]any{"title": map[string]any{"de": ""}, "size": json.Number("0")}) {
		t.Fatalf("restored working state = %+v, %v", working, err)
	}
	if _, err := service.Patch(ctx, access, user.ID, child.ID, map[string]any{"size": json.Number("4")}, 5); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("disabled inherited patch = %v", err)
	}
	service.EnableInheritanceWrites()
	patched, err := service.Patch(ctx, access, user.ID, child.ID, map[string]any{"size": json.Number("4")}, 0)
	if err != nil || patched.Version != 6 {
		t.Fatalf("patch inherited object = %+v, %v", patched, err)
	}
	working, err = service.InheritedWorkingState(ctx, access, child.ID)
	want = map[string]any{"title": map[string]any{"de": "", "en": "Coat"}, "size": json.Number("4")}
	if err != nil || !reflect.DeepEqual(working.EffectiveData, want) {
		t.Fatalf("patched effective data = %+v, %v", working, err)
	}
	if _, err := service.Patch(ctx, access, user.ID, child.ID, map[string]any{"size": json.Number("5")}, 5); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("stale patch = %v", err)
	}
	service.SetMandatoryLanguages(inheritanceMandatoryLanguages{"en"})
	// Draft save with an emptied mandatory language is accepted...
	incompleteSave, err := service.saveInheritedObject(ctx, access, user.ID, child.ID,
		map[string]any{"title": map[string]any{"en": ""}}, 6, nil)
	if err != nil {
		t.Fatalf("incomplete inherited draft save rejected: %v", err)
	}
	// ...but publishing that effective state is rejected.
	if _, err := service.publishInheritedObject(ctx, access, user.ID, child.ID, incompleteSave.Version); err == nil {
		t.Fatal("empty mandatory inherited language accepted on publish")
	}
	if _, err := service.createInheritedObject(ctx, core.UserAccess{}, &user.ID, parent.ID, "denied", nil, 0); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("creation without access = %v", err)
	}
	restricted := core.UserAccess{
		AllowedClasses: []string{"other"},
		Workspaces: []core.WorkspaceGrant{{
			RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/coat", Rights: core.RightsAll,
		}},
	}
	if _, err := service.createInheritedObject(ctx, restricted, &user.ID, parent.ID, "wrong-class", nil, 0); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("creation with class restriction = %v", err)
	}
	// Clearing a required field via an explicit null is a valid draft
	// override; publishing that child must fail (the parent was
	// unpublished above, so first republish the parent).
	if child, err := service.createInheritedObject(ctx, access, &user.ID, parent.ID, "invalid", map[string]any{"title": nil}, 0); err != nil {
		t.Fatalf("draft creation with cleared required field rejected: %v", err)
	} else if _, err := service.Publish(ctx, access, user.ID, parent.ID, 5); err != nil {
		t.Fatalf("republish parent: %v", err)
	} else if _, err := service.publishInheritedObject(ctx, access, user.ID, child.ID, 1); err == nil {
		t.Fatal("publish with cleared required field accepted")
	}
	otherClass, err := classes.Create(ctx, core.NewObjectClass{Key: "other", Name: "Other", Definition: json.RawMessage(`{"fields":[]}`)})
	if err != nil {
		t.Fatal(err)
	}
	other, err := service.CreateObject(ctx, access, user.ID, nil, "other", otherClass.Name, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.createInheritedObject(ctx, access, &user.ID, other.ID, "child", nil, 0); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("creation without class opt-in = %v", err)
	}
}

func TestInheritedObjectSystemLifecycle(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	classes := store.NewObjectClasses(db.Queries())
	objectService := NewObjectService(store.NewObjects(db.Pool, db.Queries()), store.NewVersions(db.Queries()), classes)
	auth := NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(ctx, "system-editor", "system-editor@example.com", "Korrekt-Pferd-42-Batterie!", "System Editor", true)
	if err != nil {
		t.Fatal(err)
	}
	class, err := classes.Create(ctx, core.NewObjectClass{
		Key: "systeminheritance", Name: "SystemInheritance",
		Definition: json.RawMessage(`{"allow_inheritance":true,"fields":[{"name":"title","type":"input","required":true}]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := objectService.CreateObject(ctx, core.UserAccess{IsAdmin: true}, user.ID, nil, "parent", class.Name, map[string]any{"title": "Parent"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := objectService.PublishSystemObject(ctx, parent.ID); err != nil {
		t.Fatalf("publish parent: %v", err)
	}
	objectService.EnableInheritanceWrites()
	child, err := objectService.CreateInheritedObject(ctx, core.UserAccess{IsAdmin: true}, user.ID, parent.ID, "child", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := objectService.PublishSystemObject(ctx, child.ID); err != nil {
		t.Fatalf("publish child: %v", err)
	}
	if _, err := objectService.UpdateSystemObject(ctx, child.ID, map[string]any{"title": "Override"}); err != nil {
		t.Fatalf("update child: %v", err)
	}
	working, err := objectService.InheritedWorkingState(ctx, core.UserAccess{IsAdmin: true}, child.ID)
	if err != nil || working.EffectiveData["title"] != "Override" {
		t.Fatalf("system update state = %+v, %v", working, err)
	}
	public, err := objectService.ObjectForTemplate(ctx, &child.ID, "")
	var publicData map[string]any
	if public != nil {
		err = json.Unmarshal(public.Data, &publicData)
	}
	if err != nil || public == nil || publicData["title"] != "Parent" {
		t.Fatalf("system draft changed published data: %+v, %v", public, err)
	}
	if _, err := objectService.PublishSystemObject(ctx, child.ID); err != nil {
		t.Fatalf("publish child override: %v", err)
	}
	public, err = objectService.ObjectForTemplate(ctx, &child.ID, "")
	publicData = nil
	if public != nil {
		err = json.Unmarshal(public.Data, &publicData)
	}
	if err != nil || public == nil || publicData["title"] != "Override" {
		t.Fatalf("published system override = %+v, %v", public, err)
	}
	if _, err := objectService.UnpublishSystemObject(ctx, child.ID); err != nil {
		t.Fatalf("unpublish child: %v", err)
	}
}

func TestClassUpdateWithInheritedObjects(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	classes := store.NewObjectClasses(db.Queries())
	objects := store.NewObjects(db.Pool, db.Queries())
	classService := NewClassServiceWithMigration(classes, objects)
	objectService := NewObjectService(objects, store.NewVersions(db.Queries()), classes)
	access := core.UserAccess{IsAdmin: true}
	auth := NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(ctx, "creator", "creator@example.com", "Korrekt-Pferd-42-Batterie!", "Creator", true)
	if err != nil {
		t.Fatal(err)
	}
	class, err := classService.Create(ctx, access, "product", "Product",
		json.RawMessage(`{"allow_inheritance":true,"fields":[{"name":"title","type":"input"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	parent, err := objectService.CreateObject(ctx, access, user.ID, nil, "parent", class.Name, map[string]any{"title": "Original"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := objectService.createInheritedObject(ctx, access, &user.ID, parent.ID, "child", nil, 0); err != nil {
		t.Fatal(err)
	}
	for _, definition := range []string{
		`{"allow_inheritance":false,"fields":[{"name":"title","type":"input"}]}`,
		`{"allow_inheritance":true,"fields":[{"name":"title","type":"textarea"}]}`,
	} {
		if _, err := classService.Update(ctx, access, class.ID, json.RawMessage(definition), true); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("unsafe class update %s = %v", definition, err)
		}
	}
	updated, err := classService.Update(ctx, access, class.ID,
		json.RawMessage(`{"allow_inheritance":true,"fields":[{"name":"title","type":"input"}],"layout":[{"type":"field","field":"title"}]}`), false)
	if err != nil {
		t.Fatalf("layout-only class update: %v", err)
	}
	if len(updated.Definition) == 0 {
		t.Fatal("layout update returned no definition")
	}
	// Purely additive: a brand-new optional field is safe — the
	// stored overrides stay untouched and the child inherits the
	// new field as empty.
	if _, err := classService.Update(ctx, access, class.ID,
		json.RawMessage(`{"allow_inheritance":true,"fields":[{"name":"title","type":"input"},{"name":"subtitle","type":"input"}]}`), false); err != nil {
		t.Fatalf("additive class update: %v", err)
	}
	// Changing an existing field (here: making it required) still
	// touches it and stays rejected while inheriting objects exist.
	if _, err := classService.Update(ctx, access, class.ID,
		json.RawMessage(`{"allow_inheritance":true,"fields":[{"name":"title","type":"input","required":true},{"name":"subtitle","type":"input"}]}`), true); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("required change on existing field = %v", err)
	}
}

func TestClassUpdateRequiresTransactionalMigrator(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	classes := store.NewObjectClasses(db.Queries())
	class, err := classes.Create(ctx, core.NewObjectClass{
		Key: "product", Name: "Product", Definition: json.RawMessage(`{"allow_inheritance":true,"fields":[]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	service := NewClassService(classes)
	if _, err := service.Update(ctx, core.UserAccess{IsAdmin: true}, class.ID,
		json.RawMessage(`{"allow_inheritance":false,"fields":[]}`), false); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("class update without transaction support = %v", err)
	}
}

func TestObjectServiceDeletionRespectsDependencies(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	classes := store.NewObjectClasses(db.Queries())
	objects := store.NewObjects(db.Pool, db.Queries())
	service := NewObjectService(objects, store.NewVersions(db.Queries()), classes)
	auth := NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(ctx, "creator", "creator@example.com", "Korrekt-Pferd-42-Batterie!", "Creator", true)
	if err != nil {
		t.Fatal(err)
	}
	class, err := classes.Create(ctx, core.NewObjectClass{
		Key: "product", Name: "Product", Definition: json.RawMessage(`{"fields":[{"name":"related","type":"relation"}]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	access := core.UserAccess{IsAdmin: true}
	target, err := service.CreateObject(ctx, access, user.ID, nil, "target", class.Name, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateObject(ctx, access, user.ID, nil, "source", class.Name,
		map[string]any{"related": json.Number(strconv.FormatInt(target.ID, 10))}, 0); err != nil {
		t.Fatal(err)
	}
	dependencies := store.NewDependencies(db.Queries(), store.NewDocuments(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), objects)
	dependencyService := NewDependenciesService(dependencies)
	dependencyService.SetObjectService(service)
	if err := service.Delete(ctx, access, target.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("user deletion of referenced object = %v", err)
	}
	if err := service.DeleteSystemObject(ctx, target.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("system deletion of referenced object = %v", err)
	}
	if err := service.DeleteForced(ctx, access, target.ID); err != nil {
		t.Fatalf("explicit forced deletion = %v", err)
	}
}

func TestInheritedLiveRelationsRetainPublishedParentReferences(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	classes := store.NewObjectClasses(db.Queries())
	objects := store.NewObjects(db.Pool, db.Queries())
	versions := store.NewVersions(db.Queries())
	service := NewObjectService(objects, versions, classes)
	auth := NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(ctx, "creator", "creator@example.com", "Korrekt-Pferd-42-Batterie!", "Creator", true)
	if err != nil {
		t.Fatal(err)
	}
	class, err := classes.Create(ctx, core.NewObjectClass{
		Key: "product", Name: "Product",
		Definition: json.RawMessage(`{"allow_inheritance":true,"fields":[{"name":"related","type":"relation"}]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	access := core.UserAccess{IsAdmin: true}
	create := func(key string, data map[string]any) core.Object {
		t.Helper()
		object, err := service.CreateObject(ctx, access, user.ID, nil, key, class.Name, data, 0)
		if err != nil {
			t.Fatal(err)
		}
		return object
	}
	liveTarget := create("live-target", nil)
	draftTarget := create("draft-target", nil)
	parent := create("parent", map[string]any{"related": json.Number(strconv.FormatInt(liveTarget.ID, 10))})
	if _, err := service.Publish(ctx, access, user.ID, parent.ID, 1); err != nil {
		t.Fatal(err)
	}
	if err := db.Queries().DeleteObjectLiveRelations(ctx, parent.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Save(ctx, access, user.ID, parent.ID, map[string]any{"related": json.Number(strconv.FormatInt(draftTarget.ID, 10))}, 2, nil); err != nil {
		t.Fatal(err)
	}
	child, err := service.createInheritedObject(ctx, access, &user.ID, parent.ID, "child", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	dependencies := store.NewDependencies(db.Queries(), store.NewDocuments(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), objects)
	dependencyService := NewDependenciesService(dependencies)
	dependencyService.SetObjectService(service)
	edges, err := dependencyService.Requires(ctx, access, core.ElementKindObject, child.ID, child.Path)
	if err != nil || len(edges) != 1 || edges[0].TargetID != draftTarget.ID {
		t.Fatalf("inherited working dependencies = %#v, %v", edges, err)
	}
	childOnly := core.UserAccess{Workspaces: []core.WorkspaceGrant{{
		ElementType: core.ElementObject, PathPrefix: child.Path, Rights: core.PathRights{View: true},
	}}}
	if _, err := dependencyService.Requires(ctx, childOnly, core.ElementKindObject, child.ID, child.Path); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("inherited dependencies without parent access = %v", err)
	}
	check := func(targetID int64, sourceIDs ...int64) {
		t.Helper()
		edges, err := dependencies.RequiredBy(ctx, core.ElementKindObject, targetID)
		if err != nil {
			t.Fatal(err)
		}
		got := make(map[int64]bool)
		for _, edge := range edges {
			if edge.TargetKind == core.ElementKindObject && edge.FieldName == "related" {
				got[edge.TargetID] = true
			}
		}
		want := make(map[int64]bool)
		for _, id := range sourceIDs {
			want[id] = true
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("references to %d = %v, want %v", targetID, got, want)
		}
	}
	check(liveTarget.ID, parent.ID)
	check(draftTarget.ID, parent.ID)
	if _, err := service.saveInheritedObject(ctx, access, user.ID, child.ID, map[string]any{"related": json.Number(strconv.FormatInt(liveTarget.ID, 10))}, 1, nil); err != nil {
		t.Fatal(err)
	}
	check(liveTarget.ID, parent.ID, child.ID)
	if _, err := service.publishInheritedObject(ctx, access, user.ID, child.ID, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := service.saveInheritedObject(ctx, access, user.ID, child.ID, map[string]any{"related": nil}, 3, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := service.unpublishInheritedObject(ctx, access, user.ID, child.ID, 4); err != nil {
		t.Fatal(err)
	}
	var liveCount int
	if err := db.Pool.QueryRow(ctx, "SELECT count(*) FROM object_live_relations WHERE source_id = $1", child.ID).Scan(&liveCount); err != nil {
		t.Fatal(err)
	}
	if liveCount != 0 {
		t.Fatalf("unpublished child retained %d live relations", liveCount)
	}
	check(liveTarget.ID, parent.ID, child.ID)
	if _, err := service.saveInheritedObject(ctx, access, user.ID, child.ID, map[string]any{"related": nil}, 5, nil); err != nil {
		t.Fatal(err)
	}
	check(liveTarget.ID, parent.ID)
	if _, err := service.Unpublish(ctx, access, user.ID, parent.ID, 3); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(ctx, "SELECT count(*) FROM object_live_relations WHERE source_id = $1", parent.ID).Scan(&liveCount); err != nil {
		t.Fatal(err)
	}
	if liveCount != 0 {
		t.Fatalf("unpublished parent retained %d live relations", liveCount)
	}
	check(liveTarget.ID, parent.ID)
	check(draftTarget.ID)
	if _, err := service.Save(ctx, access, user.ID, parent.ID, map[string]any{"related": json.Number(strconv.FormatInt(draftTarget.ID, 10))}, 4, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Publish(ctx, access, user.ID, parent.ID, 5); err != nil {
		t.Fatal(err)
	}
	check(liveTarget.ID)
	check(draftTarget.ID, parent.ID)

	legacy := create("legacy", map[string]any{"related": json.Number(strconv.FormatInt(liveTarget.ID, 10))})
	if _, err := service.Publish(ctx, access, user.ID, legacy.ID, 1); err != nil {
		t.Fatal(err)
	}
	if err := db.Queries().DeleteObjectLiveRelations(ctx, legacy.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Save(ctx, access, user.ID, legacy.ID, map[string]any{"related": json.Number(strconv.FormatInt(draftTarget.ID, 10))}, 2, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Unpublish(ctx, access, user.ID, legacy.ID, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `INSERT INTO object_live_relations
		(source_id, field_name, target_type, target_id)
		VALUES ($1, 'related', 'object', $2)`, legacy.ID, draftTarget.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.createInheritedObject(ctx, access, &user.ID, legacy.ID, "child", nil, 0); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(ctx, "SELECT count(*) FROM object_live_relations WHERE source_id = $1", legacy.ID).Scan(&liveCount); err != nil {
		t.Fatal(err)
	}
	if liveCount != 0 {
		t.Fatalf("unpublished ancestor retained %d live relations", liveCount)
	}
	check(liveTarget.ID, legacy.ID)
	check(draftTarget.ID, parent.ID)
}

func TestRestoreInheritedLocalizedNull(t *testing.T) {
	service := &ObjectService{}
	class := fields.ClassDefinition{Fields: []fields.FieldDefinition{{Name: "title", Localized: true}}}
	got, err := service.restoreObjectData(context.Background(), class, map[string]any{"title": nil}, true)
	if err != nil || !reflect.DeepEqual(got, map[string]any{"title": nil}) {
		t.Fatalf("restored localized null = %#v, %v", got, err)
	}
}

func TestResolveObjectInheritance(t *testing.T) {
	classID := int64(4)
	rootID, parentID := int64(1), int64(2)
	root := &core.Object{ID: rootID, Type: core.ObjectTypeObject, ClassID: &classID, Published: true, Data: json.RawMessage(`{"title":{"de":"Mantel","en":"Coat"},"size":"M"}`)}
	parent := &core.Object{ID: parentID, ParentID: &rootID, Type: core.ObjectTypeObject, ClassID: &classID, InheritParent: true, Published: true, Data: json.RawMessage(`{"title":{"de":""}}`)}
	child := &core.Object{ID: 3, ParentID: &parentID, Type: core.ObjectTypeObject, ClassID: &classID, InheritParent: true, Published: true, Data: json.RawMessage(`{"size":"L"}`)}
	nodes := map[int64]*core.Object{rootID: root, parentID: parent}
	load := func(_ context.Context, id int64) (*core.Object, error) { return nodes[id], nil }
	snapshot := func(_ context.Context, object *core.Object) (json.RawMessage, error) { return object.Data, nil }
	definition := fields.ClassDefinition{Fields: []fields.FieldDefinition{{Name: "title", Localized: true}, {Name: "size"}}}

	got, err := resolveObjectInheritance(context.Background(), child, definition, true, load, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"title": map[string]any{"de": "", "en": "Coat"}, "size": "L"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}

	draftSnapshot := func(_ context.Context, object *core.Object) (json.RawMessage, error) {
		if object.ID == rootID {
			return json.RawMessage(`{"title":{"de":"Entwurf","en":"Draft"},"size":"M"}`), nil
		}
		return object.Data, nil
	}
	got, err = resolveObjectInheritance(context.Background(), child, definition, true, load, draftSnapshot)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("public data must not expose drafts: %#v, %v", got, err)
	}
	got, err = resolveObjectInheritance(context.Background(), child, definition, false, load, draftSnapshot)
	if err != nil || got["title"].(map[string]any)["en"] != "Draft" {
		t.Fatalf("editor working data: %#v, %v", got, err)
	}
	root.Published = false
	if _, err := resolveObjectInheritance(context.Background(), child, definition, true, load, snapshot); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("unpublished ancestor: got %v", err)
	}
	if _, err := resolveObjectInheritance(context.Background(), child, definition, false, load, snapshot); err != nil {
		t.Fatalf("editor with unpublished ancestor: %v", err)
	}
}

func TestResolveObjectInheritanceRejectsInvalidChain(t *testing.T) {
	classID, otherClass := int64(4), int64(5)
	parentID := int64(2)
	child := &core.Object{ID: 3, ParentID: &parentID, Type: core.ObjectTypeObject, ClassID: &classID, InheritParent: true, Data: json.RawMessage(`{}`)}
	snapshot := func(_ context.Context, object *core.Object) (json.RawMessage, error) { return object.Data, nil }
	tests := []struct {
		name   string
		parent *core.Object
		want   error
	}{
		{"missing parent", nil, core.ErrNotFound},
		{"different class", &core.Object{ID: parentID, Type: core.ObjectTypeObject, ClassID: &otherClass}, core.ErrConflict},
		{"cycle", &core.Object{ID: child.ID, Type: core.ObjectTypeObject, ClassID: &classID}, core.ErrConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			load := func(context.Context, int64) (*core.Object, error) { return tt.parent, nil }
			if _, err := resolveObjectInheritance(context.Background(), child, fields.ClassDefinition{}, false, load, snapshot); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestResolveObjectInheritancePropagatesFailures(t *testing.T) {
	classID, parentID := int64(4), int64(2)
	child := &core.Object{ID: 3, ParentID: &parentID, Type: core.ObjectTypeObject, ClassID: &classID, InheritParent: true, Published: true, Data: json.RawMessage(`{}`)}
	parent := &core.Object{ID: parentID, Type: core.ObjectTypeObject, ClassID: &classID, Published: true, Data: json.RawMessage(`{}`)}
	load := func(context.Context, int64) (*core.Object, error) { return parent, nil }
	snapshot := func(_ context.Context, object *core.Object) (json.RawMessage, error) { return object.Data, nil }

	denied := func(context.Context, int64) (*core.Object, error) { return nil, core.ErrForbidden }
	if _, err := resolveObjectInheritance(context.Background(), child, fields.ClassDefinition{}, false, denied, snapshot); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("access denied: got %v", err)
	}
	failedSnapshot := func(context.Context, *core.Object) (json.RawMessage, error) { return nil, core.ErrConflict }
	if _, err := resolveObjectInheritance(context.Background(), child, fields.ClassDefinition{}, false, load, failedSnapshot); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("snapshot failure: got %v", err)
	}
	parent.Data = json.RawMessage(`[]`)
	if _, err := resolveObjectInheritance(context.Background(), child, fields.ClassDefinition{}, true, load, snapshot); err == nil {
		t.Fatal("expected invalid snapshot to fail")
	}
	child.Published = false
	if _, err := resolveObjectInheritance(context.Background(), child, fields.ClassDefinition{}, true, load, snapshot); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("unpublished object: got %v", err)
	}
}

type inheritanceMandatoryLanguages []string

func (languages inheritanceMandatoryLanguages) MandatoryLanguages(context.Context) ([]string, error) {
	return languages, nil
}

func TestPrepareInheritedCommand(t *testing.T) {
	class := fields.ClassDefinition{Fields: []fields.FieldDefinition{
		{Name: "title", FieldType: fields.FieldInput, Required: true, Localized: true},
		{Name: "size", FieldType: fields.FieldNumber},
		{Name: "note", FieldType: fields.FieldInput},
	}}
	parent := map[string]any{"title": map[string]any{"de": "Mantel", "en": "Coat"}, "size": json.Number("3")}
	overrides := map[string]any{"title": map[string]any{"de": ""}, "size": "0", "note": nil}
	service := &ObjectService{mandatory: inheritanceMandatoryLanguages{"en"}}
	command, err := service.prepareInheritedCommand(context.Background(), core.UserAccess{IsAdmin: true}, class, parent, overrides, core.ObjectVersionCommand{})
	if err != nil {
		t.Fatal(err)
	}
	var stored map[string]any
	if err := json.Unmarshal(command.Data, &stored); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"title": map[string]any{"de": ""}, "size": float64(0), "note": nil}
	if !reflect.DeepEqual(stored, want) {
		t.Fatalf("stored = %#v, want only overrides %#v", stored, want)
	}
	parent["title"].(map[string]any)["en"] = "Jacket"
	updated, err := service.prepareInheritedCommand(context.Background(), core.UserAccess{IsAdmin: true}, class, parent, overrides, core.ObjectVersionCommand{})
	if err != nil || command.ContentHash != updated.ContentHash {
		t.Fatalf("parent-only change affected override snapshot: %v", err)
	}
	service.mandatory = inheritanceMandatoryLanguages{"de", "en"}
	// Drafts stay saveable while incomplete; only a publish command
	// enforces required fields and mandatory languages.
	if _, err := service.prepareInheritedCommand(context.Background(), core.UserAccess{IsAdmin: true}, class, parent, overrides, core.ObjectVersionCommand{}); err != nil {
		t.Fatalf("draft with empty overridden mandatory language rejected: %v", err)
	}
	if _, err := service.prepareInheritedCommand(context.Background(), core.UserAccess{IsAdmin: true}, class, parent, overrides, core.ObjectVersionCommand{Kind: versioning.KindPublish}); err == nil {
		t.Fatal("empty overridden mandatory language was accepted on publish")
	}
}

type inheritanceAssets map[int64]*core.Asset

func (assets inheritanceAssets) Get(_ context.Context, id int64) (*core.Asset, error) {
	return assets[id], nil
}

func TestPrepareInheritedCommandChecksEffectiveRelations(t *testing.T) {
	class := fields.ClassDefinition{Fields: []fields.FieldDefinition{{Name: "image", FieldType: fields.FieldAsset}}}
	service := &ObjectService{assets: inheritanceAssets{
		7: {ID: 7, Path: "/images/parent", Type: core.AssetTypeImage},
		8: {ID: 8, Path: "/images/child", Type: core.AssetTypeImage},
	}}
	parent := map[string]any{"image": json.Number("7")}
	for _, tc := range []struct {
		name      string
		overrides map[string]any
		target    int64
	}{
		{"inherited", nil, 0},
		{"overridden", map[string]any{"image": json.Number("8")}, 8},
		{"cleared", map[string]any{"image": nil}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			command, err := service.prepareInheritedCommand(context.Background(), core.UserAccess{IsAdmin: true}, class, parent, tc.overrides, core.ObjectVersionCommand{})
			if err != nil {
				t.Fatal(err)
			}
			if tc.target == 0 {
				if len(command.Relations) != 0 {
					t.Fatalf("unexpected own relation = %#v", command.Relations)
				}
			} else if len(command.Relations) != 1 || command.Relations[0].TargetID != tc.target {
				t.Fatalf("own relation = %#v", command.Relations)
			}
		})
	}
	if _, err := service.prepareInheritedCommand(context.Background(), core.UserAccess{}, class, parent, nil, core.ObjectVersionCommand{}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("inherited relation without view permission: %v", err)
	}
}

func TestPrepareInheritedCommandLocalizedRelations(t *testing.T) {
	class := fields.ClassDefinition{Fields: []fields.FieldDefinition{{Name: "image", FieldType: fields.FieldAsset, Localized: true}}}
	service := &ObjectService{assets: inheritanceAssets{
		7: {ID: 7, Path: "/images/parent-de", Type: core.AssetTypeImage},
		8: {ID: 8, Path: "/images/parent-en", Type: core.AssetTypeImage},
		9: {ID: 9, Path: "/images/child", Type: core.AssetTypeImage},
	}}
	parent := map[string]any{"image": map[string]any{"de": json.Number("7"), "en": json.Number("8")}}
	overrides := map[string]any{"image": map[string]any{"de": json.Number("9"), "en": nil}}
	command, err := service.prepareInheritedCommand(context.Background(), core.UserAccess{IsAdmin: true}, class, parent, overrides, core.ObjectVersionCommand{})
	if err != nil {
		t.Fatal(err)
	}
	if string(command.Data) != `{"image":{"de":9,"en":null}}` {
		t.Fatalf("localized overrides = %s", command.Data)
	}
	if len(command.Relations) != 1 || command.Relations[0].TargetID != 9 {
		t.Fatalf("localized override relations = %#v", command.Relations)
	}
	delete(service.assets.(inheritanceAssets), 8)
	if _, err := service.prepareInheritedCommand(context.Background(), core.UserAccess{IsAdmin: true}, class, parent,
		map[string]any{"image": map[string]any{"de": json.Number("9")}}, core.ObjectVersionCommand{}); err == nil {
		t.Fatal("missing inherited relation in the other language must fail validation")
	}
}

type inheritanceCollections map[string]*store.FieldCollection

func (collections inheritanceCollections) Get(_ context.Context, key string) (*store.FieldCollection, error) {
	return collections[key], nil
}

func TestPrepareInheritedCommandNormalizesCollectionOverrides(t *testing.T) {
	class := fields.ClassDefinition{Fields: []fields.FieldDefinition{{Name: "items", FieldType: fields.FieldCollection}}}
	service := &ObjectService{
		assets: inheritanceAssets{8: {ID: 8, Path: "/images/child", Type: core.AssetTypeImage}},
		collections: inheritanceCollections{
			"sample": {Key: "sample", Fields: json.RawMessage(`{"fields":[{"name":"image","type":"asset"}]}`)},
		},
	}
	overrides := map[string]any{"items": []any{map[string]any{"type": "sample", "data": map[string]any{"image": "8"}}}}
	command, err := service.prepareInheritedCommand(context.Background(), core.UserAccess{IsAdmin: true}, class, nil, overrides, core.ObjectVersionCommand{})
	if err != nil {
		t.Fatal(err)
	}
	if string(command.Data) != `{"items":[{"data":{"image":8},"type":"sample"}]}` {
		t.Fatalf("collection override not normalized: %s", command.Data)
	}
	if len(command.Relations) != 1 || command.Relations[0].TargetID != 8 {
		t.Fatalf("collection relation = %#v", command.Relations)
	}
}

func TestCreateObjectInheritsFromTreeParent(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	classes := store.NewObjectClasses(db.Queries())
	objects := store.NewObjects(db.Pool, db.Queries())
	versions := store.NewVersions(db.Queries())
	service := NewObjectService(objects, versions, classes)
	auth := NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(ctx, "creator", "creator@example.com", "Korrekt-Pferd-42-Batterie!", "Creator", true)
	if err != nil {
		t.Fatal(err)
	}
	class, err := classes.Create(ctx, core.NewObjectClass{
		Key: "product", Name: "Product",
		Definition: json.RawMessage(`{"allow_inheritance":true,"fields":[{"name":"title","type":"input","localized":true}]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	plain, err := classes.Create(ctx, core.NewObjectClass{
		Key: "note", Name: "Note",
		Definition: json.RawMessage(`{"fields":[{"name":"title","type":"input"}]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	access := core.UserAccess{IsAdmin: true}
	parent, err := service.CreateObject(ctx, access, user.ID, nil, "coat", class.Name,
		map[string]any{"title": map[string]any{"de": "Mantel", "en": "Coat"}}, 0)
	if err != nil {
		t.Fatal(err)
	}

	// Without the release gate the child stays a normal object.
	ungated, err := service.CreateObject(ctx, access, user.ID, &parent.ID, "plain-child", class.Name, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ungated.InheritParent {
		t.Fatalf("child inherited while inheritance writes are disabled: %+v", ungated)
	}

	service.EnableInheritanceWrites()
	child, err := service.CreateObject(ctx, access, user.ID, &parent.ID, "large", class.Name,
		map[string]any{"title": map[string]any{"de": ""}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !child.InheritParent || child.ParentID == nil || *child.ParentID != parent.ID {
		t.Fatalf("created child = %+v", child)
	}
	working, err := service.InheritedWorkingState(ctx, access, child.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"title": map[string]any{"de": "", "en": "Coat"}}
	if !reflect.DeepEqual(working.EffectiveData, want) ||
		!reflect.DeepEqual(working.Overrides, map[string]any{"title": map[string]any{"de": ""}}) {
		t.Fatalf("created working state = %+v", working)
	}

	// A different class under the same parent and a class without the
	// class opt-in stay normal objects.
	foreign, err := service.CreateObject(ctx, access, user.ID, &parent.ID, "note", plain.Name, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if foreign.InheritParent {
		t.Fatalf("foreign class inherited: %+v", foreign)
	}
	plainParent, err := service.CreateObject(ctx, access, user.ID, nil, "notes", plain.Name, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	noOptIn, err := service.CreateObject(ctx, access, user.ID, &plainParent.ID, "draft", plain.Name, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if noOptIn.InheritParent {
		t.Fatalf("class without inheritance opt-in inherited: %+v", noOptIn)
	}
}
