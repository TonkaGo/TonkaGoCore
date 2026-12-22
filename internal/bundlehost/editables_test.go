package bundlehost

import (
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// A bundle that reads, changes and saves a page twice keeps its first
// change: DocumentEditables returns the saved draft, not the live state.
func TestBundleHostDocumentEditablesAreTheWorkingState(t *testing.T) {
	db := dbtest.New(t)
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	host := &Host{documents: documents}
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
	host := &Host{documents: documents}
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

func TestBundleTranslationPreservesConcurrentEdit(t *testing.T) {
	db := dbtest.New(t)
	ctx := db.Ctx
	q := db.Queries()
	s := service.NewDocumentService(store.NewDocuments(db.Pool, q), store.NewVersions(q))
	h := &Host{documents: s, languages: service.NewLanguageService(store.NewLanguages(q))}
	var uid int64
	if err := db.Pool.QueryRow(ctx, `INSERT INTO users (username,email,password_hash,display_name) VALUES ('writer','w@example.test','x','W') RETURNING id`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	a := core.UserAccess{UserID: uid, IsAdmin: true}
	access := bundleaccess.FromUser(a)
	if _, err := h.languages.Create(ctx, a, core.Language{Code: "en_gb", Name: "English", Active: true}); err != nil {
		t.Fatal(err)
	}
	home := int64(1)
	src, err := s.Create(ctx, a, uid, core.NewDocument{SiteID: 1, ParentID: &home, Key: "DE", Language: "de", Type: "document"})
	if err != nil {
		t.Fatal(err)
	}
	rows := []bundle.Editable{{Name: "intro", Type: "input", Data: map[string]any{"text": "Hallo"}}}
	if err = h.SaveDocumentEditables(ctx, access, src.ID, rows); err != nil {
		t.Fatal(err)
	}
	translate := func(from string, items []bundle.Editable) ([]bundle.Editable, error) {
		if from != "de" || items[0].Data["text"] != "Hallo" {
			t.Fatal(from, items)
		}
		items[0].Data["text"] = "Hello"
		return items, nil
	}
	if _, _, err = h.TranslateDocumentBranch(ctx, access, src.ID, "xx", true, 0, nil, translate); err == nil {
		t.Fatal("unknown language")
	}
	made, _, err := h.TranslateDocumentBranch(ctx, access, src.ID, "en_gb", true, 0, nil, translate)
	if err != nil || made != 1 {
		t.Fatal(made, err)
	}
	target, err := s.GetByPath(ctx, a, "/EN")
	if err != nil || target == nil || target.Published {
		t.Fatal(target, err)
	}
	out, err := h.DocumentEditables(ctx, access, target.ID)
	if err != nil || out[0].Data["text"] != "Hello" {
		t.Fatal(out, err)
	}
	if err = h.SaveDocumentEditables(store.RequireEmptyTranslation(ctx), access, target.ID, rows); err == nil {
		t.Fatal("overwrote editor")
	}
}
