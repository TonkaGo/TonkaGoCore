package service

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// TestWebsiteSettingsRejectDuplicateKey: a key is unique per scope
// (site + name + language); creating or renaming onto an existing
// key is a conflict and never overwrites the old value.
func TestWebsiteSettingsRejectDuplicateKey(t *testing.T) {
	db := dbtest.New(t)
	svc := NewWebsiteSettingsService(store.NewWebsiteSettings(db.Queries()))
	admin := core.UserAccess{UserID: 1, IsAdmin: true}

	first, err := svc.Set(db.Ctx, admin, 0, nil, "phone", "text", "", "123")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Set(db.Ctx, admin, 0, nil, " phone ", "text", "", "999"); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("duplicate create = %v, want conflict", err)
	}
	if got, _ := svc.ValueOf(db.Ctx, nil, "phone"); got != "123" {
		t.Fatalf("value overwritten: %q", got)
	}
	// Same name in another language or another site is a different key.
	if _, err := svc.Set(db.Ctx, admin, 0, nil, "phone", "text", "de", "de-value"); err != nil {
		t.Fatalf("other language: %v", err)
	}
	site := int64(1)
	if _, err := svc.Set(db.Ctx, admin, 0, &site, "phone", "text", "", "site-value"); err != nil {
		t.Fatalf("other site: %v", err)
	}
	// Renaming onto an existing key is rejected too; saving itself is fine.
	other, err := svc.Set(db.Ctx, admin, 0, nil, "fax", "text", "", "1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Set(db.Ctx, admin, other.ID, nil, "phone", "text", "", "1"); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("rename onto existing = %v, want conflict", err)
	}
	if _, err := svc.Set(db.Ctx, admin, first.ID, nil, "phone", "text", "", "456"); err != nil {
		t.Fatalf("update itself: %v", err)
	}
}
