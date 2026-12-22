package store_test

import (
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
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

	entries, _, err := logs.List(db.Ctx, store.EmailLogFilter{Limit: 10})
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
	entries, _, err := logs.List(db.Ctx, store.EmailLogFilter{Limit: 10})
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

func TestEmailLogContentPagesAndRetention(t *testing.T) {
	db := dbtest.New(t)
	logs := store.NewEmailLogs(db.Queries())
	var last store.EmailLogEntry
	for index := range 5 {
		entry, err := logs.Insert(db.Ctx, store.EmailLogEntry{
			Subject: "Mail " + string(rune('A'+index)), Sender: "site@example.test", Recipients: []string{"a_b@example.test"},
			Cc: []string{"copy@example.test"}, Status: "sent", HTML: "<p>x</p>", Params: []byte(`{"name":"Anna"}`),
			Attachments: []store.EmailLogAttachment{{Name: "a.pdf", Type: "application/pdf", Size: 12}},
		})
		if err != nil {
			t.Fatal(err)
		}
		last = entry
	}
	entry, err := logs.Get(db.Ctx, last.ID)
	if err != nil || entry.HTML != "<p>x</p>" || string(entry.Params) != `{"name": "Anna"}` ||
		len(entry.Attachments) != 1 || entry.Attachments[0].Size != 12 || len(entry.Bcc) != 0 || entry.Cc[0] != "copy@example.test" {
		t.Fatalf("entry = %+v, %v", entry, err)
	}
	if entry, err := logs.Get(db.Ctx, last.ID+100); entry != nil || err != nil {
		t.Fatalf("unknown entry = %+v, %v", entry, err)
	}
	page, total, err := logs.List(db.Ctx, store.EmailLogFilter{Limit: 2})
	if err != nil || total != 5 || len(page) != 2 || page[0].ID != last.ID || !page[0].HasContent || page[0].HTML != "" {
		t.Fatalf("first page = %+v, %d, %v", page, total, err)
	}
	next, _, err := logs.List(db.Ctx, store.EmailLogFilter{Limit: 10, Before: page[1].ID})
	if err != nil || len(next) != 3 {
		t.Fatalf("second page = %+v, %v", next, err)
	}
	for search, want := range map[string]int64{"copy@": 5, "mail c": 1, "a_b": 5, "axb": 0, "%": 0} {
		if _, total, err := logs.List(db.Ctx, store.EmailLogFilter{Limit: 1, Search: search}); err != nil || total != want {
			t.Errorf("search %q = %d, %v, want %d", search, total, err, want)
		}
	}
	// Young mails stay even beyond the newest ones.
	if deleted, err := logs.DeleteOld(db.Ctx, 2, time.Now().AddDate(0, 0, -1)); err != nil || deleted != 0 {
		t.Fatalf("young mails deleted: %d, %v", deleted, err)
	}
	if deleted, err := logs.DeleteOld(db.Ctx, 100, time.Now().Add(time.Hour)); err != nil || deleted != 0 {
		t.Fatalf("below the limit deleted: %d, %v", deleted, err)
	}
	if deleted, err := logs.DeleteOld(db.Ctx, 2, time.Now().Add(time.Hour)); err != nil || deleted != 3 {
		t.Fatalf("deleted = %d, %v", deleted, err)
	}
}
