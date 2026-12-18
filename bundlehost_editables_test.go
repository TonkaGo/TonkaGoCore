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

// The editor draft of a user: no version, invisible for others, gone with
// the next save of the user.
func TestBundleHostDraftEditablesCreateNoVersion(t *testing.T) {
	db := dbtest.New(t)
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	host := &bundleHost{documents: documents}
	var siteID int64
	if err := db.Pool.QueryRow(db.Ctx, `SELECT id FROM sites ORDER BY id LIMIT 1`).Scan(&siteID); err != nil {
		t.Fatal(err)
	}
	users := make([]core.UserAccess, 2)
	for i, name := range []string{"one", "two"} {
		if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO users (username,email,password_hash,display_name) VALUES ($1,$1 || '@example.test','x',$1) RETURNING id`, name).Scan(&users[i].UserID); err != nil {
			t.Fatal(err)
		}
		users[i].IsAdmin = true
	}
	document, err := documents.Create(db.Ctx, users[0], users[0].UserID, core.NewDocument{SiteID: siteID, Key: "draft-page", Type: core.DocumentTypeDocument, Language: "de"})
	if err != nil {
		t.Fatal(err)
	}
	access, other := bundleaccess.FromUser(users[0]), bundleaccess.FromUser(users[1])
	row := func(name string) bundle.Editable {
		return bundle.Editable{Name: name, Type: "input", Data: map[string]any{"text": name}}
	}
	if err := host.SaveDocumentEditables(db.Ctx, access, document.ID, []bundle.Editable{row("intro")}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"outro", "extra"} {
		editables, err := host.DraftEditables(db.Ctx, access, document.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := host.SaveDraftEditables(db.Ctx, access, document.ID, append(editables, row(name))); err != nil {
			t.Fatal(err)
		}
	}
	count := func(access bundle.Access) int {
		t.Helper()
		editables, err := host.DraftEditables(db.Ctx, access, document.ID)
		if err != nil {
			t.Fatal(err)
		}
		return len(editables)
	}
	if own, foreign := count(access), count(other); own != 3 || foreign != 1 {
		t.Errorf("draft has %d editables, the other user sees %d", own, foreign)
	}
	versions, err := documents.History(db.Ctx, users[0], document.ID)
	if err != nil || len(versions) != 1 {
		t.Errorf("versions = %d, %v", len(versions), err)
	}
}
