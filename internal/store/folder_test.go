package store_test

import (
	"context"
	"database/sql"
	"errors"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
	"github.com/TonkaGo/TonkaGoCore/migration"
	"testing"
	"testing/fstest"
)

func TestFolderRollbackRetryAndRepeat(t *testing.T) {
	db := dbtest.New(t)
	files := fstest.MapFS{
		"0002_reshape/migration.json": {Data: []byte(`{"description":"reshape","script":true}`)},
		"0002_reshape/up.sql":         {Data: []byte("CREATE TABLE probe(value integer); INSERT INTO probe VALUES(1);")},
		"0002_reshape/down.sql":       {Data: []byte("DROP TABLE probe;")},
	}
	fail := true
	steps := migration.Steps{
		Migrate: func(ctx context.Context, tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, "UPDATE probe SET value=value+1")
			return err
		},
		Verify: func(ctx context.Context, tx *sql.Tx) error {
			if fail {
				return errors.New("verification failed")
			}
			var n int
			if err := tx.QueryRowContext(ctx, "SELECT value FROM probe").Scan(&n); err != nil {
				return err
			}
			if n != 2 {
				return errors.New("unexpected data")
			}
			return nil
		}}
	source := migration.Files{FS: files, Scripts: map[string]migration.Steps{"0002_reshape": steps}}
	run := func() error { return store.MigrateBundle(db.Ctx, db.URL, "probe", source) }
	if run() == nil {
		t.Fatal("verification ignored")
	}
	fail = false
	for range 2 {
		if err := run(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.MigrateDown(db.Ctx, db.URL, store.MigrationSet{Name: "probe", Bundle: true, FS: source}, 0); err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
}
