package store_test

import (
	"encoding/json"
	"testing"

	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func TestNewsletterRecipientCandidates(t *testing.T) {
	db := dbtest.New(t)
	var class, otherClass, otherSite int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO object_classes (key, name, definition)
		VALUES ('contact', 'Contact', '{}') RETURNING id`).Scan(&class); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO object_classes (key, name, definition)
		VALUES ('other', 'Other', '{}') RETURNING id`).Scan(&otherClass); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO sites (key, name) VALUES ('other', 'Other') RETURNING id`).Scan(&otherSite); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO objects (key, path, type, class_id, published, data) VALUES
		('published', '/published', 'object', $1, true, '{"group":"news"}'),
		('draft', '/draft', 'object', $1, false, '{"group":"news"}'),
		('different', '/different', 'object', $1, true, '{"group":"other"}'),
		('other-class', '/other-class', 'object', $2, true, '{"group":"news"}'),
		('folder', '/folder', 'folder', $1, true, '{"group":"news"}')`, class, otherClass); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO newsletter_consents (site_id, email, status, consent_text, confirmed_at) VALUES
		(1, 'confirmed@example.test', 'confirmed', 'Updates', now()),
		(1, 'revoked@example.test', 'unsubscribed', 'Updates', now()),
		($1, 'other-site@example.test', 'confirmed', 'Updates', now())`, otherSite); err != nil {
		t.Fatal(err)
	}
	source := store.NewNewsletterRecipientSource(db.Pool, db.Queries())
	published, draft := true, false
	for _, tt := range []struct {
		name      string
		published *bool
		want      []string
	}{
		{"all", nil, []string{"/published", "/draft"}},
		{"published", &published, []string{"/published"}},
		{"draft", &draft, []string{"/draft"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			objects, consents, err := source.Candidates(db.Ctx, 1, class, tt.published, json.RawMessage(`{"group":"news"}`))
			if err != nil {
				t.Fatal(err)
			}
			if len(objects) != len(tt.want) || len(consents) != 1 || consents[0].Email != "confirmed@example.test" {
				t.Fatalf("objects=%v consents=%v", objects, consents)
			}
			for i, path := range tt.want {
				if objects[i].Path != path {
					t.Fatalf("object path = %q, want %q", objects[i].Path, path)
				}
			}
		})
	}
	for _, filter := range []json.RawMessage{nil, json.RawMessage(`null`), json.RawMessage(`[]`), json.RawMessage(`{`)} {
		if _, _, err := source.Candidates(db.Ctx, 1, class, nil, filter); err == nil {
			t.Fatalf("accepted invalid filter %q", filter)
		}
	}
}
