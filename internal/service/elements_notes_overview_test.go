package service

import (
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// TestListNotesOverview: the cross-element overview lists notes newest
// first, only for elements the user may view; vanished elements are
// skipped.
func TestListNotesOverview(t *testing.T) {
	db := dbtest.New(t)
	var userID, openID, hiddenID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO users (username,email,password_hash,display_name) VALUES ('notes-editor','notes@example.test','test','Editor') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id,key,path,type) VALUES (1,'open','/open','document') RETURNING id`).Scan(&openID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id,key,path,type) VALUES (1,'hidden','/hidden','document') RETURNING id`).Scan(&hiddenID); err != nil {
		t.Fatal(err)
	}
	extras := NewElementExtrasService(store.NewElementExtras(db.Queries(), store.NewDocuments(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), store.NewObjects(db.Pool, db.Queries())), nil)
	admin := core.UserAccess{UserID: userID, IsAdmin: true}
	add := func(id int64, title string) {
		t.Helper()
		if _, err := extras.AddNote(db.Ctx, admin, userID, core.ElementKindDocument, id, map[int64]string{openID: "/open", hiddenID: "/hidden"}[id], core.NewElementNote{Type: "content", Title: title}); err != nil {
			t.Fatal(err)
		}
	}
	add(openID, "first")
	add(hiddenID, "secret")
	add(openID, "second")
	// A note of an element that does not exist (any more).
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO element_notes (element_kind, element_id, type, title) VALUES ('document', 999999, 'notice', 'orphan')`); err != nil {
		t.Fatal(err)
	}

	paths := map[int64]string{openID: "/open", hiddenID: "/hidden"}
	resolve := func(kind string, id int64) (string, bool) {
		path, ok := paths[id]
		return path, ok && kind == core.ElementKindDocument
	}

	all, err := extras.ListNotesOverview(db.Ctx, admin, resolve)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || all[0].Title != "second" || all[0].Path != "/open" || all[2].Title != "first" {
		t.Fatalf("admin overview = %+v", all)
	}

	editor := core.UserAccess{UserID: userID, Workspaces: []core.WorkspaceGrant{{
		RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/open",
		Rights: core.PathRights{View: true},
	}}}
	visible, err := extras.ListNotesOverview(db.Ctx, editor, resolve)
	if err != nil {
		t.Fatal(err)
	}
	if len(visible) != 2 || visible[0].Title != "second" || visible[1].Title != "first" {
		t.Fatalf("editor overview = %+v", visible)
	}
	if none, err := extras.ListNotesOverview(db.Ctx, core.UserAccess{UserID: userID}, resolve); err != nil || len(none) != 0 {
		t.Fatalf("no-rights overview = %+v, %v", none, err)
	}
	for _, kind := range []string{"task", "review"} {
		note := core.NewElementNote{Type: kind, Title: "Review @editor"}
		if _, err := extras.AddNote(db.Ctx, editor, userID, core.ElementKindDocument, openID, "/open", note); err == nil {
			t.Fatal("viewers must not add tasks")
		}
		created, err := extras.AddNote(db.Ctx, admin, userID, core.ElementKindDocument, openID, "/open", note)
		if err != nil || created.Type != kind {
			t.Fatalf("%s: %v", kind, err)
		}
	}

}
