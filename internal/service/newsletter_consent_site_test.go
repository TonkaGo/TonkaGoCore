package service_test

import (
	"testing"

	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func TestNewsletterConsentIsScopedToSite(t *testing.T) {
	db := dbtest.New(t)
	consents := service.NewNewsletterConsentService(store.NewNewsletterConsents(db.Queries()))
	var otherSite int64
	if err := db.Pool.QueryRow(db.Ctx, "INSERT INTO sites (key, name) VALUES ($1, $2) RETURNING id", "other", "Other").Scan(&otherSite); err != nil {
		t.Fatal(err)
	}
	token, created, err := consents.Request(db.Ctx, 1, "same@example.test", "Updates")
	if err != nil || !created {
		t.Fatalf("request: %v", err)
	}
	if ok, err := consents.Confirm(db.Ctx, token); err != nil || !ok {
		t.Fatalf("confirm: %v, %v", ok, err)
	}
	if ok, err := consents.Confirmed(db.Ctx, otherSite, "same@example.test"); err != nil || ok {
		t.Fatalf("other site inherited consent: %v, %v", ok, err)
	}
	if _, created, err := consents.Request(db.Ctx, otherSite, "same@example.test", "Other updates"); err != nil || !created {
		t.Fatalf("request on other site: %v, %v", created, err)
	}
}
