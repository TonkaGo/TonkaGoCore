package store_test

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// An unknown language or website is a wrong input, not a server fault.
func TestUnknownReferencesAreInvalid(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	documents := store.NewDocuments(db.Pool, db.Queries())
	_, err := documents.Create(ctx, core.NewDocument{SiteID: 1, Key: "unknown", Path: "/unknown", Type: "document", Language: "xx"})
	if !errors.Is(err, core.ErrInvalid) {
		t.Errorf("document: %v", err)
	}
	_, err = documents.Create(ctx, core.NewDocument{SiteID: 99999, Key: "lost", Path: "/lost", Type: "document"})
	if !errors.Is(err, core.ErrInvalid) {
		t.Errorf("website: %v", err)
	}
	_, err = documents.CreateSite(ctx, core.Site{Key: "unknown", Name: "Unknown", DefaultLanguage: "xx", Domains: []string{}, ErrorDocuments: map[string]int64{}})
	if !errors.Is(err, core.ErrInvalid) {
		t.Errorf("site: %v", err)
	}
	err = store.NewSettings(db.Queries()).UpsertTranslation(ctx, store.Translation{Domain: "messages", Key: "k", Language: "xx", Text: "x"})
	if !errors.Is(err, core.ErrInvalid) {
		t.Errorf("translation: %v", err)
	}
}
