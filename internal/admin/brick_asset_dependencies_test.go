package admin_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func TestAPIBrickAssetDependencies(t *testing.T) {
	handler, auth, db, state := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	var documentID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id, key, path, type) VALUES (1, 'brick-deps', '/brick-deps', 'document') RETURNING id`).Scan(&documentID); err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, 4)
	for i := range ids {
		name := fmt.Sprintf("brick-asset-%d", i)
		if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (filename, path, type) VALUES ($1, $2, 'image') RETURNING id`, name, "/"+name).Scan(&ids[i]); err != nil {
			t.Fatal(err)
		}
	}
	dependencies := store.NewDependencies(db.Queries(), store.NewDocuments(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), store.NewObjects(db.Pool, db.Queries()))
	dependencies.SetBrickTypes(stubBrickTypes{
		"photo":   {Key: "photo", Fields: []core.BrickField{{Name: "picture", Type: "asset"}}},
		"gallery": {Key: "gallery", Settings: []core.BrickField{{Name: "pictures", Type: "assetlist"}}},
	})
	state.Dependencies = service.NewDependenciesService(dependencies)
	state.Dependencies.SetTreeServices(state.Documents, state.Assets)
	data := fmt.Sprintf(`{"bricks":[{"type":"photo","data":{"picture":{"asset_id":"%d"}}},{"type":"gallery","data":{"pictures":["%d","%d"],"unrelated":"%d"}}]}`, ids[0], ids[1], ids[2], ids[3])
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO document_editables_draft (document_id, name, type, data) VALUES ($1, 'areas:content', 'block', $2::jsonb)`, documentID, data); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"asc", "desc"} {
		code, result := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/assets/grid?q=brick-asset&sort=linked&per_page=1&dir="+dir, "", nil)
		if code != http.StatusOK {
			t.Fatalf("grid %d %v", code, result)
		}
		items, _ := apiMap(t, result)["items"].([]any)
		if len(items) != 1 || apiMap(t, apiMap(t, items[0])["usage"])["linked"] != (dir == "desc") {
			t.Fatalf("grid link %s: %v", dir, result)
		}
	}
	for _, id := range ids[:3] {
		code, result := apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/assets/"+itoa(int(id)), token, nil)
		if code != http.StatusConflict {
			t.Fatalf("referenced asset %d delete = %d: %v", id, code, result)
		}
	}
	code, result := apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/assets/"+itoa(int(ids[3])), token, nil)
	if code != http.StatusNoContent {
		t.Fatalf("unrelated asset delete = %d: %v", code, result)
	}
	code, result = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/dependencies/document/"+itoa(int(documentID)), "", nil)
	requires, _ := apiMap(t, result)["requires"].([]any)
	if code != http.StatusOK || len(requires) != 3 {
		t.Fatalf("document asset dependencies = %d: %v", code, result)
	}
}
