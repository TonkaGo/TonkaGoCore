package admin_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

type failingDependencies struct{}

func (failingDependencies) Requires(context.Context, string, int64) ([]core.DependencyEdge, error) {
	return nil, errors.New("dependency lookup failed")
}
func (failingDependencies) RequiredBy(context.Context, string, int64) ([]core.DependencyEdge, error) {
	return nil, errors.New("dependency lookup failed")
}
func (failingDependencies) WithPaths(_ context.Context, edges []core.DependencyEdge) []core.DependencyEdge {
	return edges
}

func TestAPIBrickFolderDependencies(t *testing.T) {
	handler, auth, db, state := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}

	cookies, token := loggedInAPISession(t, handler)
	var documentID, folderID, otherID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id, key, path, type)
		VALUES (1, 'folder-gallery', '/folder-gallery', 'document') RETURNING id`).Scan(&documentID); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		name string
		id   *int64
	}{{"gallery-folder", &folderID}, {"other-folder", &otherID}} {
		if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (filename, path, type) VALUES ($1, $2, 'folder') RETURNING id`,
			item.name, "/"+item.name).Scan(item.id); err != nil {
			t.Fatal(err)
		}
	}
	dependencies := store.NewDependencies(db.Queries(), store.NewDocuments(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), store.NewObjects(db.Pool, db.Queries()))
	dependencies.SetBrickTypes(stubBrickTypes{
		"gallery": {Key: "gallery", Settings: []core.BrickField{{Name: "pictures", Type: "asset_folder"}, {Name: "color", Type: "select"}}},
	})
	state.Dependencies = service.NewDependenciesService(dependencies)
	data := fmt.Sprintf(`{"bricks":[{"type":"gallery","data":{"pictures":"+00%d","color":"%d"}}]}`, folderID, otherID)
	for _, query := range []string{
		`INSERT INTO document_editables (document_id, name, type, data) VALUES ($1, 'areas:content', 'block', $2::jsonb)`,
		`INSERT INTO document_editables_draft (document_id, name, type, data) VALUES ($1, 'areas:content', 'block', to_jsonb($2::text))`,
	} {
		if _, err := db.Pool.Exec(db.Ctx, query, documentID, data); err != nil {
			t.Fatal(err)
		}
	}
	code, result := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/dependencies/asset/"+itoa(int(folderID)), "", nil)
	if code != http.StatusOK {
		t.Fatalf("folder dependencies = %d: %v", code, result)
	}
	requiredBy, _ := apiMap(t, result)["required_by"].([]any)
	if len(requiredBy) != 1 || apiMap(t, requiredBy[0])["target_id"] != float64(documentID) {
		t.Fatalf("folder required_by = %v", result)
	}
	code, result = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/dependencies/document/"+itoa(int(documentID)), "", nil)
	requires, _ := apiMap(t, result)["requires"].([]any)
	if code != http.StatusOK || len(requires) != 1 || apiMap(t, requires[0])["target_id"] != float64(folderID) {
		t.Fatalf("document requires = %d: %v", code, result)
	}
	code, result = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/assets/"+itoa(int(folderID)), token, nil)
	if code != http.StatusConflict {
		t.Fatalf("folder delete = %d: %v", code, result)
	}
	code, result = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/assets/"+itoa(int(otherID)), token, nil)
	if code != http.StatusNoContent {
		t.Fatalf("unrelated folder delete = %d: %v", code, result)
	}
	if _, err := db.Pool.Exec(db.Ctx, `DELETE FROM document_editables WHERE document_id = $1`, documentID); err != nil {
		t.Fatal(err)
	}
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/assets/"+itoa(int(folderID)), token, nil)
	if code != http.StatusConflict {
		t.Fatalf("draft-only folder delete = %d", code)
	}
	state.Dependencies = service.NewDependenciesService(failingDependencies{})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptestRequest(t, http.MethodDelete,
		"/admin/api/v1/assets/"+itoa(int(folderID)), cookies, token, "", ""))
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("dependency error delete = %d: %s", recorder.Code, recorder.Body.String())
	}
	state.Dependencies = service.NewDependenciesService(dependencies)
	code, result = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/assets/"+itoa(int(folderID))+"?force=true", token, nil)
	if code != http.StatusNoContent {
		t.Fatalf("forced delete = %d: %v", code, result)
	}
}
