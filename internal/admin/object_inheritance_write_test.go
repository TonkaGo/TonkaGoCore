package admin_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestAPIInheritedObjectWrites(t *testing.T) {
	handler, auth, db, state := testState(t)
	user, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	access := core.UserAccess{IsAdmin: true}
	_, err = state.Classes.Create(db.Ctx, access, "product", "Product",
		json.RawMessage(`{"allow_inheritance":true,"fields":[{"name":"title","type":"input"},{"name":"size","type":"number"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	parent, err := state.Objects.CreateObject(db.Ctx, access, user.ID, nil, "coat", "Product", map[string]any{"title": "Mantel"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := state.Objects.Publish(db.Ctx, access, user.ID, parent.ID, 1); err != nil {
		t.Fatal(err)
	}
	create := map[string]any{"kind": "object", "key": "large", "parent_id": parent.ID, "inherit_parent": true}
	if code, _ := apiRequest(t, handler, "", http.MethodPost, "/admin/api/v1/objects", "", create); code != http.StatusForbidden {
		t.Fatalf("anonymous create = %d", code)
	}
	if code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/objects", token, create); code != http.StatusConflict {
		t.Fatalf("disabled inherited create = %d, %v", code, body)
	}
	state.Objects.EnableInheritanceWrites()
	code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/objects", token, create)
	if code != http.StatusCreated {
		t.Fatalf("create inherited = %d, %v", code, body)
	}
	childID := int(apiMap(t, body)["id"].(float64))
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/objects", token,
		map[string]any{"kind": "object", "key": "small", "parent_id": parent.ID, "inherit_parent": true})
	if code != http.StatusCreated {
		t.Fatalf("create second inherited child = %d, %v", code, body)
	}
	secondChildID := int(apiMap(t, body)["id"].(float64))
	reorderPath := "/admin/api/v1/objects/reorder"
	code, body = apiRequest(t, handler, cookies, http.MethodPost, reorderPath, "",
		map[string]any{"parent_id": parent.ID, "ids": []int{secondChildID, childID}})
	if code != http.StatusForbidden {
		t.Fatalf("reorder without CSRF token = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodPost, reorderPath, token,
		map[string]any{"parent_id": parent.ID, "ids": []int{secondChildID, childID}})
	if code != http.StatusNoContent {
		t.Fatalf("reorder inherited siblings = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodGet,
		"/admin/api/v1/objects?parent_id="+itoa(int(parent.ID)), "", nil)
	if code != http.StatusOK {
		t.Fatalf("list reordered inherited siblings = %d, %v", code, body)
	}
	siblings := body.([]any)
	if len(siblings) != 2 || int(apiMap(t, siblings[0])["id"].(float64)) != secondChildID {
		t.Fatalf("sibling order = %v", siblings)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodPost, reorderPath, token,
		map[string]any{"parent_id": parent.ID, "ids": []int{childID}})
	if code != http.StatusConflict {
		t.Fatalf("incomplete sibling order = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodPost,
		"/admin/api/v1/objects/"+itoa(childID)+"/move", token, map[string]any{"parent_id": nil})
	if code != http.StatusConflict {
		t.Fatalf("moving inherited child = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodGet,
		"/admin/api/v1/objects?parent_id="+itoa(int(parent.ID)), "", nil)
	if code != http.StatusOK || len(body.([]any)) != 2 ||
		int(apiMap(t, body.([]any)[1])["id"].(float64)) != childID {
		t.Fatalf("inherited child parent/order changed after rejected move = %d, %v", code, body)
	}
	path := "/admin/api/v1/objects/" + itoa(childID)
	if code, body := apiRequest(t, handler, cookies, http.MethodPut, path, token,
		map[string]any{"data": map[string]any{"title": "legacy"}, "base_version": 1}); code != http.StatusConflict {
		t.Fatalf("legacy save = %d, %v", code, body)
	}
	if code, body := apiRequest(t, handler, cookies, http.MethodPut, path, token,
		map[string]any{"overrides": map[string]any{"size": 0}, "base_version": 1}); code != http.StatusOK {
		t.Fatalf("save overrides = %d, %v", code, body)
	}
	if code, body := apiRequest(t, handler, cookies, http.MethodPut, path, token,
		map[string]any{"overrides": map[string]any{}, "base_version": 1}); code != http.StatusConflict {
		t.Fatalf("stale overrides = %d, %v", code, body)
	}
	if code, body := apiRequest(t, handler, cookies, http.MethodPost, path+"/publish", token,
		map[string]any{"base_version": 2}); code != http.StatusOK {
		t.Fatalf("publish = %d, %v", code, body)
	}
	if code, body := apiRequest(t, handler, cookies, http.MethodPost, path+"/unpublish", token,
		map[string]any{"base_version": 3}); code != http.StatusOK {
		t.Fatalf("unpublish = %d, %v", code, body)
	}
	if code, body := apiRequest(t, handler, cookies, http.MethodPost, path+"/restore", token,
		map[string]any{"number": 1}); code != http.StatusOK {
		t.Fatalf("restore = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodGet, path, "", nil)
	if code != http.StatusOK || len(apiMap(t, apiMap(t, body)["inheritance"])["overrides"].(map[string]any)) != 0 {
		t.Fatalf("restored overrides = %d, %v", code, body)
	}
	if code, body := apiRequest(t, handler, cookies, http.MethodPatch, path+"?base_version=5", "",
		map[string]any{"size": 7}); code != http.StatusForbidden {
		t.Fatalf("patch without CSRF token = %d, %v", code, body)
	}
	if code, body := apiRequest(t, handler, cookies, http.MethodPatch, path+"?base_version=5", token,
		map[string]any{"size": 7}); code != http.StatusOK {
		t.Fatalf("patch inherited object = %d, %v", code, body)
	}
	if code, body := apiRequest(t, handler, cookies, http.MethodPatch, path+"?base_version=5", token,
		map[string]any{"title": "stale"}); code != http.StatusConflict {
		t.Fatalf("stale inherited patch = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodGet, path, "", nil)
	if code != http.StatusOK {
		t.Fatalf("read patched object = %d, %v", code, body)
	}
	inheritance := apiMap(t, apiMap(t, body)["inheritance"])
	overrides := apiMap(t, inheritance["overrides"])
	effective := apiMap(t, inheritance["effective_data"])
	if len(overrides) != 1 || overrides["size"] != float64(7) || effective["title"] != "Mantel" {
		t.Fatalf("patched inheritance = %v", inheritance)
	}
	gridPath := "/admin/api/v1/objects/grid?class=product&q=Mantel&per_page=1&page=2"
	if code, _ := apiRequest(t, handler, "", http.MethodGet, gridPath, "", nil); code != http.StatusUnauthorized {
		t.Fatalf("anonymous grid = %d", code)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodGet, gridPath, "", nil)
	if code != http.StatusOK {
		t.Fatalf("inherited grid = %d, %v", code, body)
	}
	grid := apiMap(t, body)
	items, ok := grid["items"].([]any)
	if !ok || grid["total"] != float64(3) || len(items) != 1 {
		t.Fatalf("inherited grid pagination = %v", grid)
	}
	item := apiMap(t, items[0])
	data := apiMap(t, item["data"])
	if item["id"] != float64(childID) || data["title"] != "Mantel" || data["size"] != float64(7) {
		t.Fatalf("inherited grid row = %v", item)
	}
}

func TestAPIObjectInheritsAutomatically(t *testing.T) {
	handler, auth, db, state := testState(t)
	user, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	access := core.UserAccess{IsAdmin: true}
	if _, err := state.Classes.Create(db.Ctx, access, "product", "Product",
		json.RawMessage(`{"allow_inheritance":true,"fields":[{"name":"title","type":"input"}]}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := state.Classes.Create(db.Ctx, access, "note", "Note",
		json.RawMessage(`{"fields":[]}`)); err != nil {
		t.Fatal(err)
	}
	parent, err := state.Objects.CreateObject(db.Ctx, access, user.ID, nil, "coat", "Product", map[string]any{"title": "Mantel"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	state.Objects.EnableInheritanceWrites()

	// Omitting inherit_parent inherits from the tree parent automatically.
	code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/objects", token,
		map[string]any{"kind": "object", "key": "large", "parent_id": parent.ID, "class": "product"})
	if code != http.StatusCreated {
		t.Fatalf("create child = %d, %v", code, body)
	}
	childID := int(apiMap(t, body)["id"].(float64))
	code, body = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/objects/"+itoa(childID), "", nil)
	if code != http.StatusOK {
		t.Fatalf("read child = %d, %v", code, body)
	}
	detail := apiMap(t, body)
	if apiMap(t, detail["object"])["inherit_parent"] != true {
		t.Fatalf("child did not inherit: %v", detail["object"])
	}
	inheritance := apiMap(t, detail["inheritance"])
	if len(apiMap(t, inheritance["overrides"])) != 0 ||
		apiMap(t, inheritance["effective_data"])["title"] != "Mantel" {
		t.Fatalf("inherited child data = %v", inheritance)
	}

	// A different class under the same parent stays a normal object.
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/objects", token,
		map[string]any{"kind": "object", "key": "plain", "parent_id": parent.ID, "class": "note"})
	if code != http.StatusCreated {
		t.Fatalf("create foreign child = %d, %v", code, body)
	}
	plainID := int(apiMap(t, body)["id"].(float64))
	code, body = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/objects/"+itoa(plainID), "", nil)
	if code != http.StatusOK || apiMap(t, body)["inheritance"] != nil {
		t.Fatalf("foreign child detail = %d, %v", code, body)
	}
}
