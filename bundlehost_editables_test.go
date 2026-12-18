package tonkago

import (
	"testing"

	"github.com/tonkago/tonkago/bundle"
	"github.com/tonkago/tonkago/internal/bundleaccess"
	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

// A bundle that reads, changes and saves a page twice keeps its first
// change: DocumentEditables returns the saved draft, not the live state.
func TestBundleHostDocumentEditablesAreTheWorkingState(t *testing.T) {
	db := dbtest.New(t)
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	host := &bundleHost{documents: documents}
	var userID, siteID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO users (username,email,password_hash,display_name) VALUES ('w','w@example.test','x','W') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `SELECT id FROM sites ORDER BY id LIMIT 1`).Scan(&siteID); err != nil {
		t.Fatal(err)
	}
	admin := core.UserAccess{UserID: userID, IsAdmin: true}
	document, err := documents.Create(db.Ctx, admin, userID, core.NewDocument{SiteID: siteID, Key: "bundle-page", Type: core.DocumentTypeDocument, Language: "de"})
	if err != nil {
		t.Fatal(err)
	}
	access := bundleaccess.FromUser(admin)
	for _, name := range []string{"intro", "outro"} {
		editables, err := host.DocumentEditables(db.Ctx, access, document.ID)
		if err != nil {
			t.Fatal(err)
		}
		editables = append(editables, bundle.Editable{Name: name, Type: "input", Data: map[string]any{"text": name}})
		if err := host.SaveDocumentEditables(db.Ctx, access, document.ID, editables); err != nil {
			t.Fatal(err)
		}
	}
	editables, err := host.DocumentEditables(db.Ctx, access, document.ID)
	if err != nil || len(editables) != 2 {
		t.Fatalf("editables = %+v, %v", editables, err)
	}
}
