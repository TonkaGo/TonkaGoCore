package admin_test

import (
	"fmt"
	"net/http"
	"testing"
)

func TestAPIPDFEditableDependencies(t *testing.T) {
	handler, auth, db, _ := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "s3cret-password", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	var documentID, assetID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id,key,path,type) VALUES (1,'pdf-deps','/pdf-deps','page') RETURNING id`).Scan(&documentID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (filename,path,type,mime_type) VALUES ('file.pdf','/file.pdf','document','application/pdf') RETURNING id`).Scan(&assetID); err != nil {
		t.Fatal(err)
	}
	data := fmt.Sprintf(`{"asset_id":"%d"}`, assetID)
	for _, query := range []string{
		`INSERT INTO document_editables (document_id,name,type,data) VALUES ($1,'pdf','core/pdf',$2::jsonb)`,
		`INSERT INTO document_editables_draft (document_id,name,type,data) VALUES ($1,'pdf','core/pdf',to_jsonb($2::text))`,
	} {
		if _, err := db.Pool.Exec(db.Ctx, query, documentID, data); err != nil {
			t.Fatal(err)
		}
	}
	code, result := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/dependencies/asset/"+itoa(int(assetID)), "", nil)
	requiredBy, _ := apiMap(t, result)["required_by"].([]any)
	if code != http.StatusOK || len(requiredBy) != 1 || apiMap(t, requiredBy[0])["target_id"] != float64(documentID) {
		t.Fatalf("asset required_by = %d: %v", code, result)
	}
	code, result = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/dependencies/document/"+itoa(int(documentID)), "", nil)
	requires, _ := apiMap(t, result)["requires"].([]any)
	if code != http.StatusOK || len(requires) == 0 || apiMap(t, requires[0])["target_id"] != float64(assetID) {
		t.Fatalf("document requires = %d: %v", code, result)
	}
	if _, err := db.Pool.Exec(db.Ctx, `DELETE FROM document_editables WHERE document_id = $1`, documentID); err != nil {
		t.Fatal(err)
	}
	code, result = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/assets/"+itoa(int(assetID)), token, nil)
	if code != http.StatusConflict {
		t.Fatalf("draft-only delete = %d: %v", code, result)
	}
}
