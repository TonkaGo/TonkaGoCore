package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestDocumentEditableReplacementRollsBackOnFailure(t *testing.T) {
	db := dbtest.New(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	documents := store.NewDocuments(db.Pool, db.Queries())
	assets := store.NewAssets(db.Pool, db.Queries())
	asset, err := assets.Create(ctx, core.NewAsset{
		Filename: "rollback-editable", Path: "/rollback-editable", Type: core.AssetTypeImage,
		Metadata: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	var documentID int64
	if err := db.Pool.QueryRow(ctx, `INSERT INTO documents (site_id, key, path, type)
		VALUES (1, 'editable-test', '/editable-test', 'document') RETURNING id`).Scan(&documentID); err != nil {
		t.Fatal(err)
	}

	for _, scope := range []struct {
		name    string
		replace func(context.Context, int64, []core.DocumentEditable) error
		list    func(context.Context, int64) ([]core.DocumentEditable, error)
	}{
		{"live", documents.ReplaceEditablesLive, documents.ListEditablesLive},
		{"draft", documents.SaveEditablesDraft, documents.ListEditablesDraft},
	} {
		t.Run(scope.name, func(t *testing.T) {
			original := []core.DocumentEditable{{
				Name: "old", Type: "image", Data: json.RawMessage(`{"asset_id":` + strconv.FormatInt(asset.ID, 10) + `}`),
			}}
			if err := scope.replace(ctx, documentID, original); err != nil {
				t.Fatal(err)
			}
			replacement := []core.DocumentEditable{
				{Name: "new", Type: "input", Data: json.RawMessage(`"new"`)},
				{Name: "invalid", Type: "input", Data: json.RawMessage(`{`)},
			}
			if err := scope.replace(ctx, documentID, replacement); err == nil {
				t.Fatal("replacement with invalid JSON succeeded")
			}
			got, err := scope.list(ctx, documentID)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].Name != "old" || got[0].Type != "image" || !json.Valid(got[0].Data) {
				t.Fatalf("original editables not preserved: %+v", got)
			}
			var data struct {
				AssetID int64 `json:"asset_id"`
			}
			if err := json.Unmarshal(got[0].Data, &data); err != nil || data.AssetID != asset.ID {
				t.Fatalf("original editable data not preserved: %s (%v)", got[0].Data, err)
			}
		})
	}
}

func TestConcurrentDocumentEditableReplacementsRemainWhole(t *testing.T) {
	db := dbtest.New(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	documents := store.NewDocuments(db.Pool, db.Queries())
	var documentID int64
	if err := db.Pool.QueryRow(ctx, `INSERT INTO documents (site_id, key, path, type)
			VALUES (1, 'concurrent-editables', '/concurrent-editables', 'document') RETURNING id`).Scan(&documentID); err != nil {
		t.Fatal(err)
	}

	_, err := db.Pool.Exec(ctx, `
			CREATE FUNCTION pause_first_editable() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				IF NEW.name = 'first' THEN
					PERFORM pg_advisory_xact_lock(73015509);
				END IF;
				RETURN NEW;
			END $$;
			CREATE TRIGGER pause_live BEFORE INSERT ON document_editables
				FOR EACH ROW EXECUTE FUNCTION pause_first_editable();
			CREATE TRIGGER pause_draft BEFORE INSERT ON document_editables_draft
				FOR EACH ROW EXECUTE FUNCTION pause_first_editable()`)
	if err != nil {
		t.Fatal(err)
	}
	for _, scope := range []struct {
		name    string
		replace func(context.Context, int64, []core.DocumentEditable) error
		list    func(context.Context, int64) ([]core.DocumentEditable, error)
	}{
		{"live", documents.ReplaceEditablesLive, documents.ListEditablesLive},
		{"draft", documents.SaveEditablesDraft, documents.ListEditablesDraft},
	} {
		t.Run(scope.name, func(t *testing.T) {
			editable := func(name string) []core.DocumentEditable {
				return []core.DocumentEditable{{Name: name, Type: "input", Data: json.RawMessage(`"value"`)}}
			}
			if err := scope.replace(ctx, documentID, editable("old")); err != nil {
				t.Fatal(err)
			}
			conn, err := db.Pool.Acquire(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Release()
			if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(73015509)"); err != nil {
				t.Fatal(err)
			}
			locked := true
			defer func() {
				if locked {
					_, _ = conn.Exec(context.Background(), "SELECT pg_advisory_unlock(73015509)")
				}
			}()
			waitForLocks := func(want int) {
				t.Helper()
				for {
					var count int
					if err := db.Pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
							WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&count); err != nil {
						t.Fatal(err)
					}
					if count >= want {
						return
					}
					select {
					case <-ctx.Done():
						t.Fatal(ctx.Err())
					case <-time.After(10 * time.Millisecond):
					}
				}
			}
			first := make(chan error, 1)
			go func() { first <- scope.replace(ctx, documentID, editable("first")) }()
			waitForLocks(1)
			second := make(chan error, 1)
			go func() { second <- scope.replace(ctx, documentID, editable("second")) }()
			waitForLocks(2)
			if _, err := conn.Exec(ctx, "SELECT pg_advisory_unlock(73015509)"); err != nil {
				t.Fatal(err)
			}
			locked = false
			if err := <-first; err != nil {
				t.Fatal(err)
			}
			if err := <-second; err != nil {
				t.Fatal(err)
			}
			got, err := scope.list(ctx, documentID)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].Name != "second" {
				t.Fatalf("concurrent replacements produced a mixed set: %+v", got)
			}
		})
	}
}

func TestDocumentEditableReferencesSerializeWithAssetDeletion(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	documents := store.NewDocuments(db.Pool, db.Queries())
	assets := store.NewAssets(db.Pool, db.Queries())
	var documentID int64
	if err := db.Pool.QueryRow(ctx, `INSERT INTO documents (site_id, key, path, type)
		VALUES (1, 'editable-reference-race', '/editable-reference-race', 'document') RETURNING id`).Scan(&documentID); err != nil {
		t.Fatal(err)
	}
	asset, err := assets.Create(ctx, core.NewAsset{
		Filename: "editable-reference", Path: "/editable-reference", Type: core.AssetTypeImage,
		Metadata: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	dependencies := store.NewDependencies(db.Queries(), documents, assets, store.NewObjects(db.Pool, db.Queries()))
	editable := []core.DocumentEditable{{
		Name: "image", Type: "image", Data: json.RawMessage(`{"asset_id":` + strconv.FormatInt(asset.ID, 10) + `}`),
	}}

	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Queries().WithTx(tx).LockRelationTarget(ctx, core.RelationTargetLockKey(core.RelationTargetAsset, asset.ID)); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := documents.SaveEditablesDraft(ctx, documentID, editable); !errors.Is(err, core.ErrConflict) {
		_ = tx.Rollback(ctx)
		t.Fatalf("editable write during asset deletion = %v, want conflict", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	if err := documents.SaveEditablesDraft(ctx, documentID, editable); err != nil {
		t.Fatalf("save editable reference: %v", err)
	}
	edges, err := dependencies.RequiredBy(ctx, core.RelationTargetAsset, asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(edges) != 1 || edges[0].TargetID != documentID || edges[0].FieldName != "image" {
		t.Fatalf("asset dependencies = %+v", edges)
	}
}
