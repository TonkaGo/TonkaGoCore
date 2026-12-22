package service

import (
	"encoding/json"
	"reflect"
	"strconv"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestInheritedObjectFieldTypes(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	classes := store.NewObjectClasses(db.Queries())
	objects := store.NewObjects(db.Pool, db.Queries())
	assets := store.NewAssets(db.Pool, db.Queries())
	collections := store.NewFieldCollections(db.Queries())
	service := NewObjectService(objects, store.NewVersions(db.Queries()), classes)
	service.SetRelationTargets(assets, store.NewDocuments(db.Pool, db.Queries()))
	service.SetCollectionStore(collections)
	service.EnableInheritanceWrites()
	access := core.UserAccess{IsAdmin: true}

	auth := NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(ctx, "creator", "creator@example.com", "Korrekt-Pferd-42-Batterie!", "Creator", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := collections.Create(ctx, "spec", "Specification", "", "",
		json.RawMessage(`{"fields":[{"name":"label","type":"input"}]}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := classes.Create(ctx, core.NewObjectClass{
		Key: "target", Name: "Target", Definition: json.RawMessage(`{"fields":[]}`),
	}); err != nil {
		t.Fatal(err)
	}
	target1, err := service.CreateObject(ctx, access, user.ID, nil, "target-one", "Target", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	target2, err := service.CreateObject(ctx, access, user.ID, nil, "target-two", "Target", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	image1, err := assets.Create(ctx, core.NewAsset{Filename: "one", Path: "/one", Type: core.AssetTypeImage, Metadata: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	image2, err := assets.Create(ctx, core.NewAsset{Filename: "two", Path: "/two", Type: core.AssetTypeImage, Metadata: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}

	definition := json.RawMessage(`{"allow_inheritance":true,"fields":[
		{"name":"input","type":"input"},
		{"name":"firstname","type":"firstname"},
		{"name":"lastname","type":"lastname"},
		{"name":"email","type":"email"},
		{"name":"textarea","type":"textarea"},
		{"name":"wysiwyg","type":"wysiwyg"},
		{"name":"number","type":"number"},
		{"name":"checkbox","type":"checkbox"},
		{"name":"newsletteractive","type":"newsletteractive"},
		{"name":"newsletterconfirmed","type":"newsletterconfirmed"},
		{"name":"gender","type":"gender"},
		{"name":"date","type":"date"},
		{"name":"datetime","type":"datetime"},
		{"name":"time","type":"time"},
		{"name":"select","type":"select","options":["one","two"]},
		{"name":"multiselect","type":"multiselect","options":["one","two"]},
		{"name":"asset","type":"asset"},
		{"name":"assets","type":"assets"},
		{"name":"relation","type":"relation"},
		{"name":"relations","type":"relations"},
		{"name":"collection","type":"fieldcollection","options":["spec"]},
		{"name":"localized","type":"input","localized":true},
		{"name":"localized_asset","type":"asset","localized":true},
		{"name":"localized_collection","type":"fieldcollection","localized":true,"options":["spec"]}
	]}`)
	if _, err := classes.Create(ctx, core.NewObjectClass{Key: "inheritancefields", Name: "InheritanceFields", Definition: definition}); err != nil {
		t.Fatal(err)
	}
	number := func(id int64) json.Number { return json.Number(strconv.FormatInt(id, 10)) }
	entries := func(label string) []any {
		return []any{map[string]any{"type": "spec", "data": map[string]any{"label": label}}}
	}
	parentValues := map[string]any{
		"input": "Parent", "firstname": "Ada", "lastname": "Lovelace", "email": "parent@example.org",
		"textarea": "Parent\ntext", "wysiwyg": "<p>Parent</p>", "number": json.Number("12"),
		"checkbox": true, "newsletteractive": true, "newsletterconfirmed": true, "gender": "female",
		"date": "2026-12-10", "datetime": "2026-12-10T12:30", "time": "12:30",
		"select": "one", "multiselect": []any{"one"}, "asset": number(image1.ID),
		"assets": []any{number(image1.ID)}, "relation": number(target1.ID),
		"relations": []any{number(target1.ID)}, "collection": entries("Parent"),
		"localized":            map[string]any{"de": "Eltern", "en": "Parent"},
		"localized_asset":      map[string]any{"de": number(image1.ID), "en": number(image1.ID)},
		"localized_collection": map[string]any{"de": entries("Eltern"), "en": entries("Parent")},
	}
	overrides := map[string]any{
		"input": "Child", "firstname": "Grace", "lastname": "Hopper", "email": "child@example.org",
		"textarea": "Child\ntext", "wysiwyg": "<p>Child</p>", "number": json.Number("0"),
		"checkbox": false, "newsletteractive": false, "newsletterconfirmed": false, "gender": "other",
		"date": "2026-12-11", "datetime": "2026-12-11T13:30", "time": "13:30",
		"select": "two", "multiselect": []any{"two"}, "asset": number(image2.ID),
		"assets": []any{number(image2.ID)}, "relation": number(target2.ID),
		"relations": []any{number(target2.ID)}, "collection": entries("Child"),
		"localized":            map[string]any{"de": ""},
		"localized_asset":      map[string]any{"de": number(image2.ID)},
		"localized_collection": map[string]any{"de": entries("Kind")},
	}
	parent, err := service.CreateObject(ctx, access, user.ID, nil, "inheritance-fields", "InheritanceFields", parentValues, 0)
	if err != nil {
		t.Fatalf("create parent: %v", err)
	}
	child, err := service.CreateInheritedObject(ctx, access, user.ID, parent.ID, "child", nil, 0)
	if err != nil {
		t.Fatalf("create child: %v", err)
	}
	parentState, err := service.InheritedWorkingState(ctx, access, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	checkData := func(stage string, got, want map[string]any) {
		t.Helper()
		if len(got) != len(want) {
			t.Errorf("%s: got %d fields, want %d", stage, len(got), len(want))
		}
		for key, expected := range want {
			if !reflect.DeepEqual(got[key], expected) {
				t.Errorf("%s %s = %#v, want %#v", stage, key, got[key], expected)
			}
		}
	}
	check := func(stage string, want map[string]any) {
		t.Helper()
		state, err := service.InheritedWorkingState(ctx, access, child.ID)
		if err != nil {
			t.Fatalf("%s: %v", stage, err)
		}
		checkData(stage, state.EffectiveData, want)
	}
	checkLive := func(stage string, want map[string]any) {
		t.Helper()
		object, err := service.ObjectForTemplate(ctx, &child.ID, "")
		if err != nil || object == nil {
			t.Fatalf("%s: public object = %+v, %v", stage, object, err)
		}
		data, ok := decodeWithNumbers(object.Data).(map[string]any)
		if !ok {
			t.Fatalf("%s: invalid public data %s", stage, object.Data)
		}
		checkData(stage, data, want)
	}
	check("inherited", parentState.EffectiveData)
	if _, err := service.Publish(ctx, access, user.ID, parent.ID, 1); err != nil {
		t.Fatalf("publish parent: %v", err)
	}
	if _, err := service.Publish(ctx, access, user.ID, child.ID, 1); err != nil {
		t.Fatalf("publish child: %v", err)
	}
	checkLive("published inherited", parentState.EffectiveData)
	if _, err := service.SaveInheritedObject(ctx, access, user.ID, child.ID, overrides, 2, nil); err != nil {
		t.Fatalf("save overrides: %v", err)
	}
	expected := make(map[string]any, len(overrides))
	for key, value := range overrides {
		expected[key] = value
	}
	expected["localized"] = map[string]any{"de": "", "en": "Parent"}
	expected["localized_asset"] = map[string]any{"de": number(image2.ID), "en": number(image1.ID)}
	expected["localized_collection"] = map[string]any{"de": entries("Kind"), "en": entries("Parent")}
	check("overridden", expected)
	checkLive("unpublished overrides", parentState.EffectiveData)
	if _, err := service.Publish(ctx, access, user.ID, child.ID, 3); err != nil {
		t.Fatalf("publish overrides: %v", err)
	}
	checkLive("published overrides", expected)
	changedParent := make(map[string]any, len(parentValues))
	for key, value := range parentValues {
		changedParent[key] = value
	}
	changedParent["input"] = "Changed parent"
	changedParent["localized"] = map[string]any{"de": "Eltern", "en": "Changed parent"}
	if _, err := service.Save(ctx, access, user.ID, parent.ID, changedParent, 2, nil); err != nil {
		t.Fatalf("save parent draft: %v", err)
	}
	checkLive("parent draft isolated", expected)
	expected["localized"] = map[string]any{"de": "", "en": "Changed parent"}
	check("parent draft inherited", expected)
	if _, err := service.SaveInheritedObject(ctx, access, user.ID, child.ID, map[string]any{}, 4, nil); err != nil {
		t.Fatalf("restore inheritance: %v", err)
	}
	parentState, err = service.InheritedWorkingState(ctx, access, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	check("restored", parentState.EffectiveData)
	if _, err := service.Publish(ctx, access, user.ID, parent.ID, 3); err != nil {
		t.Fatalf("publish parent update: %v", err)
	}
	if _, err := service.Publish(ctx, access, user.ID, child.ID, 5); err != nil {
		t.Fatalf("publish restored inheritance: %v", err)
	}
	checkLive("published restored inheritance", parentState.EffectiveData)
}
