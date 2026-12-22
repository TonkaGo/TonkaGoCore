package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

func TestRelationTargetLockWithSingleConnectionPool(t *testing.T) {
	db := dbtest.New(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	config, err := pgxpool.ParseConfig(db.URL)
	if err != nil {
		t.Fatal(err)
	}
	config.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	queries := sqlc.New(pool)
	dependencies := store.NewDependencies(queries, store.NewDocuments(pool, queries), store.NewAssets(pool, queries), store.NewObjects(pool, queries))
	if err := dependencies.WithTargetLock(ctx, core.RelationTargetObject, 1, func() error {
		var value int
		return pool.QueryRow(ctx, "SELECT 1").Scan(&value)
	}); err != nil {
		t.Fatalf("target lock exhausted the application pool: %v", err)
	}
}

func TestInheritedCreateLocksAncestorRelationSnapshots(t *testing.T) {
	db := dbtest.New(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	classes := store.NewObjectClasses(db.Queries())
	objects := store.NewObjects(db.Pool, db.Queries())
	dependencies := store.NewDependencies(db.Queries(), store.NewDocuments(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), objects)
	class, err := classes.Create(ctx, core.NewObjectClass{
		Key: "product", Name: "Product", Definition: json.RawMessage(`{"allow_inheritance":true,"fields":[]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := objects.Create(ctx, core.Object{
		Key: "parent", Path: "/parent", Type: core.ObjectTypeObject, ClassID: &class.ID,
		Published: true, Data: json.RawMessage(`{}`),
	}, core.ObjectVersionCommand{})
	if err != nil {
		t.Fatal(err)
	}
	target, err := objects.Create(ctx, core.Object{
		Key: "target", Path: "/target", Type: core.ObjectTypeObject, ClassID: &class.ID, Data: json.RawMessage(`{}`),
	}, core.ObjectVersionCommand{})
	if err != nil {
		t.Fatal(err)
	}
	chain, err := objects.InheritanceChain(ctx, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	relation := core.Relation{FieldName: "related", TargetType: core.RelationTargetObject, TargetID: target.ID}
	for _, scope := range []string{"working", "live"} {
		t.Run(scope, func(t *testing.T) {
			locked := make(chan struct{})
			release := make(chan struct{})
			done := make(chan error, 1)
			go func() {
				done <- dependencies.WithTargetLock(ctx, core.RelationTargetObject, target.ID, func() error {
					close(locked)
					<-release
					return nil
				})
			}()
			<-locked
			command := core.ObjectVersionCommand{
				SystemActor: true, Kind: versioning.KindSave, Data: json.RawMessage(`{}`), ContentHash: scope,
				InheritanceExpected: chain,
				InheritanceWorking:  []core.ObjectRelationSnapshot{{ObjectID: parent.ID}},
				InheritanceLive:     []core.ObjectRelationSnapshot{{ObjectID: parent.ID}},
			}
			if scope == "working" {
				command.InheritanceWorking[0].Relations = []core.Relation{relation}
			} else {
				command.InheritanceLive[0].Relations = []core.Relation{relation}
			}
			_, err := objects.Create(ctx, core.Object{
				Key: scope, Path: "/parent/" + scope, Type: core.ObjectTypeObject, ParentID: &parent.ID,
				ClassID: &class.ID, InheritParent: true, Data: json.RawMessage(`{}`),
			}, command)
			close(release)
			if lockErr := <-done; lockErr != nil {
				t.Fatal(lockErr)
			}
			if !errors.Is(err, core.ErrConflict) {
				t.Fatalf("create while ancestor %s reference is locked = %v", scope, err)
			}
		})
	}
}

func TestRelationTargetDeleteRaces(t *testing.T) {
	for _, kind := range []string{core.RelationTargetObject, core.RelationTargetAsset, core.RelationTargetDocument} {
		t.Run(kind, func(t *testing.T) {
			db := dbtest.New(t)
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			objects := store.NewObjects(db.Pool, db.Queries())
			documents := store.NewDocuments(db.Pool, db.Queries())
			assets := store.NewAssets(db.Pool, db.Queries())
			dependencies := store.NewDependencies(db.Queries(), documents, assets, objects)
			class, err := store.NewObjectClasses(db.Queries()).Create(ctx, core.NewObjectClass{
				Key: "product", Name: "Product", Definition: json.RawMessage(`{"fields":[]}`),
			})
			if err != nil {
				t.Fatal(err)
			}
			source, err := objects.Create(ctx, core.Object{
				Key: "source", Path: "/source", Type: core.ObjectTypeObject, ClassID: &class.ID, Data: json.RawMessage(`{}`),
			}, core.ObjectVersionCommand{})
			if err != nil {
				t.Fatal(err)
			}
			createTarget := func(key string) int64 {
				t.Helper()
				var id int64
				var err error
				switch kind {
				case core.RelationTargetObject:
					err = db.Pool.QueryRow(ctx, `INSERT INTO objects (key, path, type, class_id, data)
						VALUES ($1, $2, 'object', $3, '{}') RETURNING id`, key, "/"+key, class.ID).Scan(&id)
				case core.RelationTargetAsset:
					err = db.Pool.QueryRow(ctx, `INSERT INTO assets (filename, path, type)
						VALUES ($1, $2, 'image') RETURNING id`, key, "/"+key).Scan(&id)
				case core.RelationTargetDocument:
					err = db.Pool.QueryRow(ctx, `INSERT INTO documents (site_id, key, path, type)
						VALUES (1, $1, $2, 'document') RETURNING id`, key, "/"+key).Scan(&id)
				}
				if err != nil {
					t.Fatal(err)
				}
				return id
			}
			deleteTarget := func(id int64) error {
				switch kind {
				case core.RelationTargetObject:
					return objects.Delete(ctx, id)
				case core.RelationTargetAsset:
					return assets.Delete(ctx, id)
				default:
					return documents.Delete(ctx, id)
				}
			}

			// A save must fail promptly while a delete holds the lock, and
			// still fail after the target is gone.
			deletedID := createTarget("delete-first")
			locked := make(chan struct{})
			release := make(chan struct{})
			deleteDone := make(chan error, 1)
			go func() {
				deleteDone <- dependencies.WithTargetLock(ctx, kind, deletedID, func() error {
					close(locked)
					<-release
					return deleteTarget(deletedID)
				})
			}()
			<-locked
			save := func() error {
				_, err := objects.SaveVersion(ctx, core.ObjectVersionCommand{
					ObjectID: source.ID, SystemActor: true, Kind: versioning.KindSave,
					Data: json.RawMessage(`{}`), ContentHash: "delete-first", BaseVersion: 0,
					Relations: []core.Relation{{FieldName: "target", TargetType: kind, TargetID: deletedID}},
				})
				return err
			}
			if err := save(); !errors.Is(err, core.ErrConflict) {
				t.Fatalf("save during delete = %v", err)
			}
			close(release)
			if err := <-deleteDone; err != nil {
				t.Fatalf("delete: %v", err)
			}
			if err := save(); !errors.Is(err, core.ErrConflict) {
				t.Fatalf("save after delete = %v", err)
			}

			// A reference committed before the delete check must be seen.
			referencedID := createTarget("save-first")
			tx, err := db.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(context.Background()) }()
			queries := db.Queries().WithTx(tx)
			if err := queries.LockRelationTarget(ctx, core.RelationTargetLockKey(kind, referencedID)); err != nil {
				t.Fatal(err)
			}
			if err := queries.InsertRelation(ctx, sqlc.InsertRelationParams{
				SourceType: core.RelationTargetObject, SourceID: source.ID, FieldName: "target",
				TargetType: kind, TargetID: referencedID,
			}); err != nil {
				t.Fatal(err)
			}
			guardDone := make(chan error, 1)
			go func() {
				guardDone <- dependencies.WithTargetLock(ctx, kind, referencedID, func() error {
					edges, err := dependencies.RequiredBy(ctx, kind, referencedID)
					if err != nil {
						return err
					}
					if len(edges) == 0 {
						return fmt.Errorf("committed relation was not found")
					}
					return core.ErrConflict
				})
			}()
			select {
			case err := <-guardDone:
				t.Fatalf("delete guard did not wait for save: %v", err)
			case <-time.After(100 * time.Millisecond):
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			if err := <-guardDone; !errors.Is(err, core.ErrConflict) {
				t.Fatalf("delete guard after save = %v", err)
			}
		})
	}
}
