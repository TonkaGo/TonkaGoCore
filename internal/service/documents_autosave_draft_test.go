package service_test

// Document autosave drafts (ARCHITECTURE.md Â§5.7 rule 3, Â§6.4): upserts
// write no version, explicit saves, publishes and restores discard only
// the calling user's stale draft, and drafts stay private per user.

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func newDraftFixtures(t *testing.T) (*service.DocumentService, *store.Versions, core.UserAccess, core.UserAccess, int64) {
	t.Helper()
	db := dbtest.New(t)
	versions := store.NewVersions(db.Queries())
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), versions)
	mkUser := func(name string) core.UserAccess {
		t.Helper()
		var id int64
		if err := db.Pool.QueryRow(db.Ctx,
			`INSERT INTO users (username,email,password_hash,display_name) VALUES ($1,$2,'test',$1) RETURNING id`,
			name, name+"@example.test").Scan(&id); err != nil {
			t.Fatalf("create user %s: %v", name, err)
		}
		return core.UserAccess{UserID: id, IsAdmin: true}
	}
	first := mkUser("draft-first")
	second := mkUser("draft-second")
	var siteID int64
	if err := db.Pool.QueryRow(db.Ctx, `SELECT id FROM sites ORDER BY id LIMIT 1`).Scan(&siteID); err != nil {
		t.Fatalf("load site: %v", err)
	}
	document, err := documents.Create(db.Ctx, first, first.UserID, core.NewDocument{SiteID: siteID, Key: "draft-page", Type: core.DocumentTypeDocument, Language: "de"})
	if err != nil {
		t.Fatalf("create page: %v", err)
	}
	return documents, versions, first, second, document.ID
}

func draftHeadline(text string) []core.DocumentEditable {
	return []core.DocumentEditable{{Name: "headline", Type: "input", Data: []byte(text)}}
}

func TestSaveAutoSaveDraftUpsertsWithoutVersions(t *testing.T) {
	documents, versions, first, _, pageID := newDraftFixtures(t)
	ctx := t.Context()
	draft, err := documents.SaveAutoSaveDraft(ctx, first, first.UserID, pageID, draftHeadline(`"Erster Entwurf"`))
	if err != nil {
		t.Fatalf("save draft: %v", err)
	}
	if draft == nil || draft.BaseVersion == nil || *draft.BaseVersion != 0 {
		t.Fatalf("draft = %+v, want base version 0", draft)
	}
	if draft.UpdatedAt.IsZero() {
		t.Fatal("updated_at missing")
	}
	if _, err := documents.SaveAutoSaveDraft(ctx, first, first.UserID, pageID, draftHeadline(`"Zweiter Entwurf"`)); err != nil {
		t.Fatalf("save draft again: %v", err)
	}
	history, err := versions.List(ctx, core.ElementDocument, pageID)
	if err != nil {
		t.Fatalf("list versions: %v", err)
	}
	if len(history) != 0 {
		t.Fatalf("autosave created %d versions, want 0", len(history))
	}
	stored, err := versions.GetDraft(ctx, core.ElementDocument, pageID, first.UserID)
	if err != nil || stored == nil {
		t.Fatalf("stored draft = %v, %v", stored, err)
	}
	var body struct {
		Editables []struct {
			Name string `json:"name"`
			Data any    `json:"data"`
		} `json:"editables"`
	}
	if err := json.Unmarshal(stored.Snapshot, &body); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(body.Editables) != 1 || body.Editables[0].Name != "headline" || body.Editables[0].Data != "Zweiter Entwurf" {
		t.Fatalf("snapshot rows = %+v", body.Editables)
	}
}

func TestSaveEditablesDiscardsOnlyOwnDraft(t *testing.T) {
	documents, versions, first, second, pageID := newDraftFixtures(t)
	ctx := t.Context()
	for _, user := range []core.UserAccess{first, second} {
		if _, err := documents.SaveAutoSaveDraft(ctx, user, user.UserID, pageID, draftHeadline(`"Entwurf"`)); err != nil {
			t.Fatalf("save draft: %v", err)
		}
	}
	version, err := documents.SaveEditables(ctx, second, second.UserID, pageID, draftHeadline(`"Gespeichert"`))
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if version != 1 {
		t.Fatalf("version = %d, want 1", version)
	}
	firstDraft, err := versions.GetDraft(ctx, core.ElementDocument, pageID, first.UserID)
	if err != nil || firstDraft == nil {
		t.Fatalf("first user's draft must survive: %v, %v", firstDraft, err)
	}
	secondDraft, err := versions.GetDraft(ctx, core.ElementDocument, pageID, second.UserID)
	if err != nil || secondDraft != nil {
		t.Fatalf("second user's draft must be discarded: %v, %v", secondDraft, err)
	}
}

func TestPublishDiscardsOwnDraft(t *testing.T) {
	documents, versions, first, _, pageID := newDraftFixtures(t)
	ctx := t.Context()
	editables := draftHeadline(`"Entwurf"`)
	if _, err := documents.SaveAutoSaveDraft(ctx, first, first.UserID, pageID, editables); err != nil {
		t.Fatalf("save draft: %v", err)
	}
	if _, err := documents.Publish(ctx, first, first.UserID, pageID, editables); err != nil {
		t.Fatalf("publish: %v", err)
	}
	draft, err := versions.GetDraft(ctx, core.ElementDocument, pageID, first.UserID)
	if err != nil || draft != nil {
		t.Fatalf("draft after publish = %v, %v", draft, err)
	}
}

func TestRestoreVersionDiscardsOwnDraft(t *testing.T) {
	documents, versions, first, _, pageID := newDraftFixtures(t)
	ctx := t.Context()
	if _, err := documents.SaveEditables(ctx, first, first.UserID, pageID, draftHeadline(`"Version"`)); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := documents.SaveAutoSaveDraft(ctx, first, first.UserID, pageID, draftHeadline(`"Entwurf"`)); err != nil {
		t.Fatalf("save draft: %v", err)
	}
	if _, err := documents.RestoreVersion(ctx, first, first.UserID, pageID, 1); err != nil {
		t.Fatalf("restore: %v", err)
	}
	draft, err := versions.GetDraft(ctx, core.ElementDocument, pageID, first.UserID)
	if err != nil || draft != nil {
		t.Fatalf("draft after restore = %v, %v", draft, err)
	}
}

func TestAutoSaveDraftRequiresRights(t *testing.T) {
	documents, _, first, second, pageID := newDraftFixtures(t)
	ctx := t.Context()
	stranger := core.UserAccess{UserID: second.UserID}
	if _, err := documents.SaveAutoSaveDraft(ctx, stranger, stranger.UserID, pageID, draftHeadline(`"Entwurf"`)); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("save draft as stranger = %v, want forbidden", err)
	}
	if _, err := documents.AutoSaveDraft(ctx, stranger, stranger.UserID, pageID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("get draft as stranger = %v, want forbidden", err)
	}
	if _, err := documents.DiscardAutoSaveDraft(ctx, stranger, stranger.UserID, pageID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("discard draft as stranger = %v, want forbidden", err)
	}
	if draft, err := documents.AutoSaveDraft(ctx, first, first.UserID, pageID); err != nil || draft != nil {
		t.Fatalf("missing draft = %v, %v, want nil without error", draft, err)
	}
	if _, err := documents.SaveAutoSaveDraft(ctx, first, first.UserID, pageID, draftHeadline(`"Entwurf"`)); err != nil {
		t.Fatalf("save draft: %v", err)
	}
	existed, err := documents.DiscardAutoSaveDraft(ctx, first, first.UserID, pageID)
	if err != nil || !existed {
		t.Fatalf("discard = %v, %v", existed, err)
	}
	existed, err = documents.DiscardAutoSaveDraft(ctx, first, first.UserID, pageID)
	if err != nil || existed {
		t.Fatalf("second discard = %v, %v", existed, err)
	}
}
