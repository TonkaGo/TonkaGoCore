package store_test

import (
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// Password-typed fields hold hashes that every read redacts: quick
// search must not match them (an oracle for the hash), but still the
// other fields.
func TestQuickSearchSkipsPasswordFields(t *testing.T) {
	db := dbtest.New(t)
	var class int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO object_classes (key, name, definition)
		VALUES ('member', 'Member', '{"fields":[{"name":"secret","type":"password"},{"name":"city","type":"input"}]}')
		RETURNING id`).Scan(&class); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO objects (key, path, type, class_id, data)
		VALUES ('m1', '/m1', 'object', $1, '{"secret":"hashmarker123","city":"Zuerichmarker"}')`, class); err != nil {
		t.Fatal(err)
	}
	quick := store.NewQuickSearch(db.Queries())
	hits, err := quick.Search(db.Ctx, "%hashmarker%", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 0 {
		t.Fatalf("password hash matched: %+v", hits)
	}
	hits, err = quick.Search(db.Ctx, "%zuerichmarker%", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 {
		t.Fatalf("regular field hits = %+v", hits)
	}
}
