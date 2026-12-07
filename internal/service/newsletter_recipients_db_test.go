package service

import (
	"encoding/json"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func TestNewsletterRecipientPreviewWithDatabase(t *testing.T) {
	db := dbtest.New(t)
	var documentID, classID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id, key, path, type, published)
		VALUES (1, 'recipient-email', '/recipient-email', 'email', true) RETURNING id`).Scan(&documentID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO object_classes (key, name, definition)
		VALUES ('recipients', 'Recipients', '{"fields":[{"name":"email","type":"email"}]}') RETURNING id`).Scan(&classID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO objects (key, path, type, class_id, published, data) VALUES
		('published', '/published-contact', 'object', $1, true, '{"email":"published@example.test","group":"news"}'),
		('draft', '/draft-contact', 'object', $1, false, '{"email":"draft@example.test","group":"news"}'),
		('duplicate-a', '/duplicate-a', 'object', $1, false, '{"email":"same@example.test","group":"news"}'),
		('duplicate-b', '/duplicate-b', 'object', $1, true, '{"email":"same@example.test","group":"news"}'),
		('other', '/other-contact', 'object', $1, true, '{"email":"other@example.test","group":"other"}')`, classID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO newsletter_consents (site_id, email, status, consent_text, confirmed_at) VALUES
		(1, 'published@example.test', 'confirmed', 'Updates', now()),
		(1, 'draft@example.test', 'confirmed', 'Updates', now()),
		(1, 'same@example.test', 'confirmed', 'Updates', now()),
		(1, 'other@example.test', 'confirmed', 'Updates', now())`); err != nil {
		t.Fatal(err)
	}
	documents := &testNewsletterDocument{&core.Document{
		ID: documentID, SiteID: 1, Path: "/recipient-email", Type: core.DocumentTypeEmail, Published: true,
	}}
	selector := NewNewsletterRecipientSelector(
		store.NewNewsletterRecipientSource(db.Pool, db.Queries()), store.NewObjectClasses(db.Queries()), documents,
	)
	filter := NewsletterRecipientFilter{DocumentID: documentID, ClassID: classID, EmailField: "email", Data: json.RawMessage(`{"group":"news"}`)}
	result, err := selector.Preview(db.Ctx, core.UserAccess{IsAdmin: true}, filter)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Recipients) != 2 || len(result.Duplicates) != 1 || result.Duplicates[0].Email != "same@example.test" {
		t.Fatalf("all contacts: %+v", result)
	}
	published := true
	filter.Published = &published
	result, err = selector.Preview(db.Ctx, core.UserAccess{IsAdmin: true}, filter)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Recipients) != 2 || len(result.Duplicates) != 0 {
		t.Fatalf("published contacts: %+v", result)
	}
}
