package admin_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func TestAPIInheritedWorkingState(t *testing.T) {
	handler, auth, db, state := testState(t)
	user, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}

	cookies, token := loggedInAPISession(t, handler)
	access := core.UserAccess{IsAdmin: true}
	class, err := state.Classes.Create(db.Ctx, access, "product", "Product", json.RawMessage(`{"fields":[
		{"name":"title","type":"input","localized":true},
		{"name":"size","type":"input"}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	parent, err := state.Objects.CreateObject(db.Ctx, access, user.ID, nil, "coat", "Product",
		map[string]any{"title": map[string]any{"de": "Mantel", "en": "Coat"}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := state.Objects.Publish(db.Ctx, access, user.ID, parent.ID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := state.Objects.Save(db.Ctx, access, user.ID, parent.ID,
		map[string]any{"title": map[string]any{"de": "Jacke", "en": "Jacket"}}, 2, nil); err != nil {
		t.Fatal(err)
	}
	overrides := json.RawMessage(`{"size":"L","title":{"de":""}}`)
	objectRepo := store.NewObjects(db.Pool, db.Queries())
	parentChain, err := objectRepo.InheritanceChain(db.Ctx, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	child, err := objectRepo.Create(db.Ctx, core.Object{
		Key: "large", Path: "/coat/large", Type: core.ObjectTypeObject,
		ParentID: &parent.ID, ClassID: &class.ID, InheritParent: true,
		Published: true, Data: json.RawMessage(`{"size":"M"}`),
	}, core.ObjectVersionCommand{
		Kind: versioning.KindSave, UserID: user.ID, Data: overrides, ContentHash: "test",
		InheritanceExpected: parentChain, InheritanceLive: []core.ObjectRelationSnapshot{{ObjectID: parent.ID}},
		InheritanceWorking: []core.ObjectRelationSnapshot{{ObjectID: parent.ID}},
	})
	if err != nil {
		t.Fatal(err)
	}
	path := "/admin/api/v1/objects/" + itoa(int(child.ID))
	if code, _ := apiRequest(t, handler, "", http.MethodGet, path, "", nil); code != http.StatusUnauthorized {
		t.Fatalf("anonymous read = %d", code)
	}
	code, body := apiRequest(t, handler, cookies, http.MethodGet, path, "", nil)
	if code != http.StatusOK {
		t.Fatalf("read = %d, %v", code, body)
	}
	detail := apiMap(t, body)
	if apiMap(t, detail["object"])["inherit_parent"] != true {
		t.Fatalf("inheritance flag missing: %v", detail)
	}
	inheritance := apiMap(t, detail["inheritance"])
	wantOverrides := map[string]any{"size": "L", "title": map[string]any{"de": ""}}
	wantEffective := map[string]any{"size": "L", "title": map[string]any{"de": "", "en": "Jacket"}}
	if !reflect.DeepEqual(inheritance["overrides"], wantOverrides) ||
		!reflect.DeepEqual(inheritance["effective_data"], wantEffective) || inheritance["base_version"] != float64(1) {
		t.Fatalf("inheritance = %#v", inheritance)
	}
	if !reflect.DeepEqual(inheritance["parent_data"], map[string]any{"title": map[string]any{"de": "Jacke", "en": "Jacket"}}) {
		t.Fatalf("parent working data = %#v", inheritance["parent_data"])
	}
	wantOrigins := map[string]any{
		"size":  map[string]any{"object_id": float64(child.ID)},
		"title": map[string]any{"languages": map[string]any{"de": float64(child.ID), "en": float64(parent.ID)}},
	}
	if !reflect.DeepEqual(inheritance["origins"], wantOrigins) {
		t.Fatalf("origins = %#v, want %#v", inheritance["origins"], wantOrigins)
	}
	grandchild, err := store.NewObjects(db.Pool, db.Queries()).Create(db.Ctx, core.Object{
		Key: "blue", Path: "/coat/large/blue", Type: core.ObjectTypeObject,
		ParentID: &child.ID, ClassID: &class.ID, InheritParent: true,
		Data: json.RawMessage(`{"title":{"en":null},"size":null}`),
	}, core.ObjectVersionCommand{})
	if err != nil {
		t.Fatal(err)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/objects/"+itoa(int(grandchild.ID)), "", nil)
	if code != http.StatusOK {
		t.Fatalf("grandchild read = %d, %v", code, body)
	}
	origins := apiMap(t, apiMap(t, body)["inheritance"])["origins"]
	wantOrigins = map[string]any{
		"size":  map[string]any{"object_id": float64(grandchild.ID)},
		"title": map[string]any{"languages": map[string]any{"de": float64(child.ID), "en": float64(grandchild.ID)}},
	}
	if !reflect.DeepEqual(origins, wantOrigins) {
		t.Fatalf("grandchild origins = %#v, want %#v", origins, wantOrigins)
	}
	if _, err := db.Pool.Exec(db.Ctx, `UPDATE objects SET data = '{"title":null}' WHERE id = $1`, grandchild.ID); err != nil {
		t.Fatal(err)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/objects/"+itoa(int(grandchild.ID)), "", nil)
	if code != http.StatusOK {
		t.Fatalf("cleared localized field read = %d, %v", code, body)
	}
	origins = apiMap(t, apiMap(t, body)["inheritance"])["origins"]
	wantOrigins = map[string]any{
		"size":  map[string]any{"object_id": float64(child.ID)},
		"title": map[string]any{"object_id": float64(grandchild.ID)},
	}
	if !reflect.DeepEqual(origins, wantOrigins) {
		t.Fatalf("cleared localized field origins = %#v, want %#v", origins, wantOrigins)
	}
	greatGrandchild, err := store.NewObjects(db.Pool, db.Queries()).Create(db.Ctx, core.Object{
		Key: "small", Path: "/coat/large/blue/small", Type: core.ObjectTypeObject,
		ParentID: &grandchild.ID, ClassID: &class.ID, InheritParent: true,
		Data: json.RawMessage(`{"title":{"en":""}}`),
	}, core.ObjectVersionCommand{})
	if err != nil {
		t.Fatal(err)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/objects/"+itoa(int(greatGrandchild.ID)), "", nil)
	if code != http.StatusOK {
		t.Fatalf("localized override after null = %d, %v", code, body)
	}
	greatInheritance := apiMap(t, apiMap(t, body)["inheritance"])
	wantOrigins = map[string]any{
		"size":  map[string]any{"object_id": float64(child.ID)},
		"title": map[string]any{"languages": map[string]any{"en": float64(greatGrandchild.ID)}},
	}
	if !reflect.DeepEqual(greatInheritance["origins"], wantOrigins) ||
		!reflect.DeepEqual(apiMap(t, greatInheritance["effective_data"])["title"], map[string]any{"en": ""}) {
		t.Fatalf("localized override after null = %#v", greatInheritance)
	}
	for _, action := range []struct {
		method string
		url    string
		body   map[string]any
	}{
		{http.MethodPut, path, map[string]any{"data": map[string]any{"size": "XL"}, "base_version": 1}},
		{http.MethodPatch, path, map[string]any{"size": "XL"}},
		{http.MethodPost, path + "/publish", map[string]any{"base_version": 1}},
		{http.MethodPost, path + "/unpublish", map[string]any{"base_version": 1}},
		{http.MethodPost, path + "/restore", map[string]any{"number": 1}},
	} {
		code, body := apiRequest(t, handler, cookies, action.method, action.url, token, action.body)
		if code != http.StatusConflict {
			t.Fatalf("%s %s = %d, %v", action.method, action.url, code, body)
		}
	}
	if code, body := apiRequest(t, handler, cookies, http.MethodGet, path, "", nil); code != http.StatusOK ||
		!reflect.DeepEqual(apiMap(t, apiMap(t, body)["inheritance"])["overrides"], wantOverrides) {
		t.Fatalf("blocked writes changed overrides: %d, %v", code, body)
	}

	code, role := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/roles", token, map[string]any{
		"name": "Child reader", "permissions": []string{},
		"workspaces": []map[string]any{{"element_type": "object", "path_prefix": "/coat/large", "can_view": true}},
	})
	if code != http.StatusCreated {
		t.Fatalf("create role = %d, %v", code, role)
	}
	reader, err := auth.CreateUser(db.Ctx, "reader", "reader@example.com", "Korrekt-Pferd-42-Batterie!", "Reader", false)
	if err != nil {
		t.Fatal(err)
	}
	roleID := int(apiMap(t, role)["id"].(float64))
	code, body = apiRequest(t, handler, cookies, http.MethodPost,
		"/admin/api/v1/users/"+itoa(int(reader.ID))+"/roles/"+itoa(roleID), token, nil)
	if code != http.StatusOK {
		t.Fatalf("assign role = %d, %v", code, body)
	}
	readerCookies, _ := loginAs(t, handler, "reader", "Korrekt-Pferd-42-Batterie!")
	if code, body := apiRequest(t, handler, readerCookies, http.MethodGet, path, "", nil); code != http.StatusForbidden {
		t.Fatalf("read without parent access = %d, %v", code, body)
	}
}
