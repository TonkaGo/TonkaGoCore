package admin_test

// Recursive subtree deletion through the admin API: deleting a
// folder removes the whole subtree; external references into the
// subtree block it; referenced assets/objects outside the subtree
// are never deleted with it.

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func TestAPIDocumentSubtreeDelete(t *testing.T) {
	handler, auth, db, _ := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)

	var folderID, subID, pageID, siblingID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id, key, path, type, parent_id)
		VALUES (1, 'ordner', '/ordner', 'folder', NULL) RETURNING id`).Scan(&folderID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id, key, path, type, parent_id)
		VALUES (1, 'unter', '/ordner/unter', 'folder', $1) RETURNING id`, folderID).Scan(&subID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id, key, path, type, parent_id)
		VALUES (1, 'seite', '/ordner/unter/seite', 'document', $1) RETURNING id`, subID).Scan(&pageID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id, key, path, type, parent_id)
		VALUES (1, 'bleibt', '/bleibt', 'document', NULL) RETURNING id`).Scan(&siblingID); err != nil {
		t.Fatal(err)
	}

	code, result := apiRequest(t, handler, cookies, http.MethodDelete,
		fmt.Sprintf("/admin/api/v1/documents/%d", folderID), token, nil)
	if code != http.StatusNoContent {
		t.Fatalf("subtree delete = %d: %v", code, result)
	}
	for _, deleted := range []int64{subID, pageID} {
		var count int
		if err := db.Pool.QueryRow(db.Ctx, `SELECT count(*) FROM documents WHERE id = $1`, deleted).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("document %d still exists after subtree delete", deleted)
		}
	}
	var count int
	if err := db.Pool.QueryRow(db.Ctx, `SELECT count(*) FROM documents WHERE id = $1`, siblingID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatal("sibling was deleted with the subtree")
	}
}

func TestAPIAssetSubtreeDeleteBlockedByExternalReference(t *testing.T) {
	handler, auth, db, state := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)

	var documentID, folderID, childID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id, key, path, type)
		VALUES (1, 'galerie-seite', '/galerie-seite', 'document') RETURNING id`).Scan(&documentID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (filename, path, type)
		VALUES ('ordner', '/ordner', 'folder') RETURNING id`).Scan(&folderID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (parent_id, filename, path, type, mime_type)
		VALUES ($1, 'bild.png', '/ordner/bild.png', 'image', 'image/png') RETURNING id`, folderID).Scan(&childID); err != nil {
		t.Fatal(err)
	}
	// The brick inside the document editables references the child
	// asset; deleting the folder must be blocked by the guard.
	dependencies := store.NewDependencies(db.Queries(), store.NewDocuments(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), store.NewObjects(db.Pool, db.Queries()))
	dependencies.SetBrickTypes(stubBrickTypes{
		"gallery": {Key: "gallery", Fields: []core.BrickField{{Name: "pictures", Type: "assetlist"}}},
	})
	state.Dependencies = service.NewDependenciesService(dependencies)
	state.Dependencies.SetObjectService(state.Objects)
	state.Dependencies.SetTreeServices(state.Documents, state.Assets)
	data := fmt.Sprintf(`{"bricks":[{"type":"gallery","data":{"pictures":["%d"]}}]}`, childID)
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO document_editables (document_id, name, type, data)
		VALUES ($1, 'areas:content', 'block', $2::jsonb)`,
		documentID, data); err != nil {
		t.Fatal(err)
	}

	code, result := apiRequest(t, handler, cookies, http.MethodDelete,
		fmt.Sprintf("/admin/api/v1/assets/%d", folderID), token, nil)
	if code != http.StatusConflict {
		t.Fatalf("subtree delete with external reference = %d: %v", code, result)
	}

	// Force deletes the subtree but never the referencing document.
	code, result = apiRequest(t, handler, cookies, http.MethodDelete,
		fmt.Sprintf("/admin/api/v1/assets/%d?force=true", folderID), token, nil)
	if code != http.StatusNoContent {
		t.Fatalf("forced subtree delete = %d: %v", code, result)
	}
	var count int
	if err := db.Pool.QueryRow(db.Ctx, `SELECT count(*) FROM documents WHERE id = $1`, documentID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatal("referencing document was deleted with the subtree")
	}
	if err := db.Pool.QueryRow(db.Ctx, `SELECT count(*) FROM assets WHERE id = $1`, childID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("child asset still exists after forced subtree delete")
	}
}
