package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestClassUpdateSerializesWithInheritedCreate(t *testing.T) {
	db := dbtest.New(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	classes := store.NewObjectClasses(db.Queries())
	objects := store.NewObjects(db.Pool, db.Queries())
	class, err := classes.Create(ctx, core.NewObjectClass{
		Key: "product", Name: "Product", Definition: json.RawMessage(`{"allow_inheritance":true,"fields":[]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := objects.Create(ctx, core.Object{
		Key: "parent", Path: "/parent", Type: core.ObjectTypeObject, ClassID: &class.ID, Data: json.RawMessage(`{}`),
	}, core.ObjectVersionCommand{})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := db.Queries().WithTx(tx).LockInheritanceClasses(ctx, []int64{class.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO objects (parent_id, key, path, type, class_id, data, inherit_parent)
		VALUES ($1, 'child', '/parent/child', 'object', $2, '{}', true)`, parent.ID, class.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := objects.UpdateClassDefinition(ctx, class.ID, class.Definition,
			json.RawMessage(`{"allow_inheritance":false,"fields":[]}`), nil, true)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("class update did not wait for inherited create: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, core.ErrConflict) {
		t.Fatalf("class update after inherited create = %v", err)
	}
	current, err := classes.Get(ctx, class.ID)
	if err != nil || current == nil || string(current.Definition) != string(class.Definition) {
		t.Fatalf("conflicting update changed class = %+v, %v", current, err)
	}
}

func TestClassMigrationFailureRollsBackDefinition(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	classes := store.NewObjectClasses(db.Queries())
	objects := store.NewObjects(db.Pool, db.Queries())
	class, err := classes.Create(ctx, core.NewObjectClass{Key: "product", Name: "Product", Definition: json.RawMessage(`{"fields":[]}`)})
	if err != nil {
		t.Fatal(err)
	}
	object, err := objects.Create(ctx, core.Object{
		Key: "product", Path: "/product", Type: core.ObjectTypeObject,
		ClassID: &class.ID, Data: json.RawMessage(`{"old":"saved"}`),
	}, core.ObjectVersionCommand{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = objects.UpdateClassDefinition(ctx, class.ID, class.Definition, json.RawMessage(`{"fields":[{"name":"title","type":"input"}]}`),
		[]fields.MigrationOperation{{Kind: "rename", From: "old", To: "new"}, {Kind: "invalid"}}, false)
	if err == nil {
		t.Fatal("invalid migration unexpectedly succeeded")
	}
	current, err := classes.Get(ctx, class.ID)
	if err != nil || current == nil || string(current.Definition) != string(class.Definition) {
		t.Fatalf("failed migration changed class = %+v, %v", current, err)
	}
	currentObject, err := objects.Get(ctx, object.ID)
	if err != nil || currentObject == nil || string(currentObject.Data) != string(object.Data) {
		t.Fatalf("failed migration changed object = %+v, %v", currentObject, err)
	}
	if _, err := classes.Update(ctx, class.ID, json.RawMessage(`{"fields":[],"allow_inheritance":true}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := objects.UpdateClassDefinition(ctx, class.ID, class.Definition,
		json.RawMessage(`{"fields":[]}`), nil, false); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("stale class definition update = %v", err)
	}
}

func TestInheritedSaveRejectsStaleChain(t *testing.T) {
	db := dbtest.New(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	classes := store.NewObjectClasses(db.Queries())
	objects := store.NewObjects(db.Pool, db.Queries())
	class, err := classes.Create(ctx, core.NewObjectClass{
		Key: "product", Name: "Product", Definition: json.RawMessage(`{"fields":[]}`),
	})
	if err != nil {
		t.Fatal(err)
	}

	parent, err := objects.Create(ctx, core.Object{
		Key: "product", Path: "/product", Type: core.ObjectTypeObject,
		ClassID: &class.ID, Published: true, Data: json.RawMessage(`{"title":"old"}`),
	}, core.ObjectVersionCommand{})
	if err != nil {
		t.Fatal(err)
	}
	child, err := objects.Create(ctx, core.Object{
		Key: "child", Path: "/product/child", Type: core.ObjectTypeObject,
		ParentID: &parent.ID, ClassID: &class.ID, InheritParent: true, Data: json.RawMessage(`{}`),
	}, core.ObjectVersionCommand{})
	if err != nil {
		t.Fatal(err)
	}
	expected, err := objects.InheritanceChain(ctx, child.ID)
	if err != nil {
		t.Fatal(err)
	}
	command := core.ObjectVersionCommand{
		ObjectID: child.ID, SystemActor: true, Kind: versioning.KindSave,
		Data: json.RawMessage(`{"size":"L"}`), ContentHash: "size-l", BaseVersion: 0,
	}
	if _, err := objects.SaveVersion(ctx, command); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("save without a checked chain: %v", err)
	}
	command.InheritanceExpected = expected

	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `UPDATE objects SET data = '{"title":"new"}' WHERE id = $1`, parent.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := objects.SaveVersion(ctx, command)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("save did not wait for the parent lock: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, core.ErrConflict) {
		t.Fatalf("concurrent parent change: %v", err)
	}
	history, err := store.NewVersions(db.Queries()).List(ctx, core.ElementObject, child.ID)
	if err != nil || len(history) != 0 {
		t.Fatalf("conflicting save changed versions: %v, %v", history, err)
	}

	command.InheritanceExpected, err = objects.InheritanceChain(ctx, child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := objects.SaveVersion(ctx, command); err != nil {
		t.Fatalf("save with current chain: %v", err)
	}
	command.BaseVersion = 1
	command.ContentHash = "size-xl"
	command.Data = json.RawMessage(`{"size":"XL"}`)
	command.InheritanceExpected, err = objects.InheritanceChain(ctx, child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := objects.SaveVersion(ctx, core.ObjectVersionCommand{
		ObjectID: parent.ID, SystemActor: true, Kind: versioning.KindSave,
		Data: json.RawMessage(`{"title":"draft"}`), ContentHash: "draft", BaseVersion: 0,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := objects.SaveVersion(ctx, command); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("changed parent working version: %v", err)
	}

	command.InheritanceExpected, err = objects.InheritanceChain(ctx, child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := classes.Update(ctx, class.ID, json.RawMessage(`{"name":"Product","fields":[]}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := objects.SaveVersion(ctx, command); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("changed class definition: %v", err)
	}
	command.InheritanceExpected, err = objects.InheritanceChain(ctx, child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := objects.SaveVersion(ctx, command); err != nil {
		t.Fatalf("save after refreshing chain: %v", err)
	}
}

func TestInheritedCreateRejectsStaleParent(t *testing.T) {
	db := dbtest.New(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	classes := store.NewObjectClasses(db.Queries())
	objects := store.NewObjects(db.Pool, db.Queries())
	class, err := classes.Create(ctx, core.NewObjectClass{Key: "product", Name: "Product", Definition: json.RawMessage(`{"fields":[]}`)})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := objects.Create(ctx, core.Object{
		Key: "parent", Path: "/parent", Type: core.ObjectTypeObject, ClassID: &class.ID, Data: json.RawMessage(`{}`),
	}, core.ObjectVersionCommand{})
	if err != nil {
		t.Fatal(err)
	}
	child := core.Object{
		Key: "child", Path: "/parent/child", Type: core.ObjectTypeObject, ParentID: &parent.ID,
		ClassID: &class.ID, InheritParent: true, Data: json.RawMessage(`{}`),
	}
	command := core.ObjectVersionCommand{SystemActor: true, Kind: versioning.KindSave, Data: child.Data, ContentHash: "child"}
	if _, err := objects.Create(ctx, child, command); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("create without precondition = %v", err)
	}
	command.InheritanceExpected, err = objects.InheritanceChain(ctx, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := objects.SaveVersion(ctx, core.ObjectVersionCommand{
		ObjectID: parent.ID, SystemActor: true, Kind: versioning.KindSave,
		Data: json.RawMessage(`{"name":"new"}`), ContentHash: "new", BaseVersion: 0,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := objects.Create(ctx, child, command); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("create with stale parent = %v", err)
	}
	if object, err := objects.GetByPath(ctx, child.Path); err != nil || object != nil {
		t.Fatalf("stale create changed database: %+v, %v", object, err)
	}
	command.InheritanceExpected, err = objects.InheritanceChain(ctx, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := classes.UpdateIdentity(ctx, class.ID, "Renamed", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := objects.Create(ctx, child, command); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("create after class identity changed = %v", err)
	}
	command.InheritanceExpected, err = objects.InheritanceChain(ctx, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	classTx, err := db.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = classTx.Rollback(context.Background()) }()
	if _, err := classTx.Exec(ctx, `UPDATE object_classes SET definition = '{"fields":[{"name":"title","type":"input"}]}' WHERE id = $1`, class.ID); err != nil {
		t.Fatal(err)
	}
	classDone := make(chan error, 1)
	go func() {
		_, err := objects.Create(ctx, child, command)
		classDone <- err
	}()
	select {
	case err := <-classDone:
		t.Fatalf("create did not wait for class update: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := classTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-classDone; !errors.Is(err, core.ErrConflict) {
		t.Fatalf("concurrent class change during create: %v", err)
	}
	command.InheritanceExpected, err = objects.InheritanceChain(ctx, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `UPDATE objects SET data = '{"name":"concurrent"}' WHERE id = $1`, parent.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := objects.Create(ctx, child, command)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("create did not wait for parent: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, core.ErrConflict) {
		t.Fatalf("concurrent parent change during create: %v", err)
	}
	command.InheritanceExpected, err = objects.InheritanceChain(ctx, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	command.InheritanceWorking = []core.ObjectRelationSnapshot{{ObjectID: parent.ID}}
	if _, err := objects.Create(ctx, child, command); err != nil {
		t.Fatalf("create with current parent = %v", err)
	}
}
