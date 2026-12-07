package store_test

import (
	"testing"

	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func TestEmailLogStoresUnknownDelivery(t *testing.T) {
	db := dbtest.New(t)
	logs := store.NewEmailLogs(db.Queries())
	_, err := logs.Insert(db.Ctx, store.EmailLogEntry{
		Subject: "Test", Recipients: []string{"reader@example.test"}, Status: "unknown", Error: "connection lost",
	})
	if err != nil {
		t.Fatal(err)
	}

	entries, err := logs.List(db.Ctx)
	if err != nil || len(entries) != 1 || entries[0].Status != "unknown" {
		t.Fatalf("entries = %v, error = %v", entries, err)
	}
}

func TestSystemEmailLogIdentity(t *testing.T) {
	db := dbtest.New(t)
	logs := store.NewEmailLogs(db.Queries())
	actor := "system"
	entry, err := logs.Insert(db.Ctx, store.EmailLogEntry{
		Subject: "Test", Recipients: []string{"recipient@example.test"}, Status: "sent", ActorKind: &actor,
	})
	if err != nil || entry.ActorKind == nil || *entry.ActorKind != "system" || entry.SentBy != nil {
		t.Fatalf("system entry = %+v, error %v", entry, err)
	}
	entries, err := logs.List(db.Ctx)
	if err != nil || len(entries) != 1 || entries[0].ActorKind == nil || *entries[0].ActorKind != "system" {
		t.Fatalf("stored entries = %+v, error %v", entries, err)
	}
	userID := createVersionTestUser(t, db, "email-actor-test")
	_, err = logs.Insert(db.Ctx, store.EmailLogEntry{
		Recipients: []string{"recipient@example.test"}, Status: "sent", ActorKind: &actor, SentBy: &userID,
	})
	if err == nil {
		t.Fatal("system email with a user was accepted")
	}
}
