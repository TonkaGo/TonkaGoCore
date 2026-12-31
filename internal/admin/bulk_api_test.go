package admin_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func TestAPIBulkAndGridFilters(t *testing.T) {
	handler, auth, db, state := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	state.GridFilters = service.NewGridFiltersService(store.NewUserGridFilters(db.Queries()))
	state.ElementExtras = service.NewElementExtrasService(store.NewElementExtras(db.Queries(), store.NewDocuments(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), store.NewObjects(db.Pool, db.Queries())), nil)
	const api = "/admin/api/v1"
	cookies, token := loggedInAPISession(t, handler)

	for _, path := range []string{"/objects/bulk", "/assets/bulk", "/auth/me/grid-filters"} {
		if code, _ := apiRequest(t, handler, "", http.MethodPost, api+path, "", map[string]any{}); code != http.StatusUnauthorized && code != http.StatusForbidden {
			t.Errorf("%s without session = %d", path, code)
		}
		if code, _ := apiRequest(t, handler, cookies, http.MethodPost, api+path, "", map[string]any{}); code != http.StatusForbidden {
			t.Errorf("%s without CSRF token = %d", path, code)
		}
	}

	insert := func(sql string, args ...any) int {
		t.Helper()
		var id int
		if err := db.Pool.QueryRow(db.Ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	const newAsset = `INSERT INTO assets (filename, path, type, metadata, locked) VALUES ($1, '/'||$1, 'image', $2::jsonb, $3) RETURNING id`
	plain := insert(newAsset, "plain.jpg", `{"alt":{"en":"A tent"},"focus_x":0.25}`, false)
	empty := insert(newAsset, "empty.jpg", `{"alt":{"en":" "}}`, false)
	locked := insert(newAsset, "locked.jpg", `{}`, true)
	tag := insert(`INSERT INTO tags (name) VALUES ('summer') RETURNING id`)

	bulk := func(path string, body map[string]any) (int, map[string]any) {
		t.Helper()
		code, result := apiRequest(t, handler, cookies, http.MethodPost, api+path, token, body)
		return code, apiMap(t, result)
	}
	names := func(query string) []string {
		t.Helper()
		code, result := apiRequest(t, handler, cookies, http.MethodGet, api+"/assets/grid?sort=filename&"+query, "", nil)
		if code != http.StatusOK {
			t.Fatalf("grid %s = %d %v", query, code, result)
		}
		found := []string{}
		for _, item := range apiMap(t, result)["items"].([]any) {
			found = append(found, apiMap(t, item)["filename"].(string))
		}
		return found
	}
	expect := func(query string, want ...string) {
		t.Helper()
		got := names(query)
		if len(got) != len(want) {
			t.Fatalf("%s = %v, want %v", query, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s = %v, want %v", query, got, want)
			}
		}
	}
	expect("missing=alt", "empty.jpg", "locked.jpg")
	expect("updated_to=2000-01-01")

	code, result := bulk("/assets/bulk", map[string]any{
		"ids": []int{plain, empty, locked, 999999}, "action": "set", "field": "alt", "language": "de", "value": "Ein Zelt",
	})
	if code != http.StatusOK || result["done"] != float64(2) || len(result["failures"].([]any)) != 2 {
		t.Fatalf("bulk alt = %d %v", code, result)
	}
	var kept bool
	if err := db.Pool.QueryRow(db.Ctx, `SELECT metadata = '{"alt":{"en":"A tent","de":"Ein Zelt"},"focus_x":0.25}'::jsonb FROM assets WHERE id = $1`, plain).Scan(&kept); err != nil || !kept {
		t.Fatalf("other metadata changed: %v %v", kept, err)
	}
	expect("missing=alt", "locked.jpg")
	// A plain text is valid for every language and stays that way.
	if _, err := db.Pool.Exec(db.Ctx, `UPDATE assets SET metadata = metadata || '{"title":"Tent"}' WHERE id = $1`, plain); err != nil {
		t.Fatal(err)
	}
	bulk("/assets/bulk", map[string]any{"ids": []int{plain}, "action": "set", "field": "title", "language": "de", "value": "Zelt"})
	if err := db.Pool.QueryRow(db.Ctx, `SELECT metadata->'title' = '{"":"Tent","de":"Zelt"}'::jsonb FROM assets WHERE id = $1`, plain).Scan(&kept); err != nil || !kept {
		t.Fatalf("the text for all languages is gone: %v %v", kept, err)
	}
	if code, result = bulk("/assets/bulk", map[string]any{"ids": []int{plain}, "action": "add_tag", "tag_id": tag}); code != http.StatusOK || result["done"] != float64(1) {
		t.Fatalf("tag = %d %v", code, result)
	}
	expect("tag="+itoa(tag), "plain.jpg")
	if code, result = bulk("/assets/bulk", map[string]any{"ids": []int{plain}, "action": "remove_tag", "tag_id": tag}); code != http.StatusOK || result["done"] != float64(1) {
		t.Fatalf("untag = %d %v", code, result)
	}
	expect("tag=" + itoa(tag))

	tooMany := make([]int, service.MaxBulkElements+1)
	for i := range tooMany {
		tooMany[i] = i + 1
	}
	for name, body := range map[string]map[string]any{
		"none":        {"ids": []int{}, "action": "publish"},
		"too many":    {"ids": tooMany, "action": "publish"},
		"negative":    {"ids": []int{-1}, "action": "publish"},
		"no action":   {"ids": []int{1}},
		"tag missing": {"ids": []int{1}, "action": "add_tag"},
	} {
		if code, result := bulk("/objects/bulk", body); code != http.StatusBadRequest {
			t.Errorf("%s = %d %v", name, code, result)
		}
	}
	for _, query := range []string{"missing=focus_x", "updated_from=yesterday", "tag=x"} {
		if code, _ := apiRequest(t, handler, cookies, http.MethodGet, api+"/assets/grid?"+query, "", nil); code != http.StatusBadRequest {
			t.Errorf("%s = %d", query, code)
		}
	}

	if code, class := apiRequest(t, handler, cookies, http.MethodPost, api+"/classes", token, map[string]any{
		"key": "BulkItem", "name": "BulkItem", "definition": map[string]any{"fields": []map[string]any{{"name": "stock", "type": "number", "required": true}}},
	}); code != http.StatusCreated {
		t.Fatalf("class = %d %v", code, class)
	}
	objects := make([]int, 2)
	for i, key := range []string{"one", "two"} {
		code, object := apiRequest(t, handler, cookies, http.MethodPost, api+"/objects", token, map[string]any{
			"key": key, "class": "BulkItem", "kind": "object", "data": map[string]any{"stock": i},
		})
		if code != http.StatusCreated {
			t.Fatalf("object = %d %v", code, object)
		}
		objects[i] = int(apiMap(t, object)["id"].(float64))
	}
	if code, result = bulk("/objects/bulk", map[string]any{"ids": objects, "action": "set", "field": "stock", "value": 7}); code != http.StatusOK || result["done"] != float64(2) {
		t.Fatalf("set = %d %v", code, result)
	}
	if code, result = bulk("/objects/bulk", map[string]any{"ids": objects, "action": "publish"}); code != http.StatusOK || result["done"] != float64(2) {
		t.Fatalf("publish = %d %v", code, result)
	}
	conditions := url.QueryEscape(`[{"field":"stock","op":"equals","value":"7"}]`)
	code, grid := apiRequest(t, handler, cookies, http.MethodGet, api+"/objects/grid?class=bulkitem&published=true&conditions="+conditions, "", nil)
	if code != http.StatusOK || apiMap(t, grid)["total"] != float64(2) {
		t.Fatalf("filtered grid = %d %v", code, grid)
	}
	if code, _ := apiRequest(t, handler, cookies, http.MethodGet, api+"/objects/grid?class=bulkitem&conditions=%7B", "", nil); code != http.StatusBadRequest {
		t.Fatalf("broken conditions = %d", code)
	}

	if code, _ := apiRequest(t, handler, cookies, http.MethodPost, api+"/auth/me/grid-filters", token, map[string]any{"grid": "document", "name": "Drafts", "filter": map[string]any{"published": "false"}}); code != http.StatusOK {
		t.Fatalf("save document filter = %d", code)
	}
	if code, _ := apiRequest(t, handler, cookies, http.MethodPost, api+"/auth/me/grid-filters", token, map[string]any{"grid": "user", "name": "x", "filter": map[string]any{}}); code != http.StatusBadRequest {
		t.Fatalf("unknown grid = %d", code)
	}
	code, saved := apiRequest(t, handler, cookies, http.MethodPost, api+"/auth/me/grid-filters", token, map[string]any{"grid": "asset", "name": "No alt", "filter": map[string]any{"missing": "alt"}})
	if code != http.StatusOK {
		t.Fatalf("save filter = %d %v", code, saved)
	}
	filterPath := api + "/auth/me/grid-filters/" + itoa(int(apiMap(t, saved)["id"].(float64)))
	if code, _ := apiRequest(t, handler, cookies, http.MethodDelete, filterPath, token, nil); code != http.StatusNoContent {
		t.Fatalf("delete filter = %d", code)
	}
	if code, _ := apiRequest(t, handler, cookies, http.MethodDelete, filterPath, token, nil); code != http.StatusNotFound {
		t.Fatalf("second delete = %d", code)
	}
}
