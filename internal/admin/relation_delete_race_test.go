package admin_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

func TestAPIDeleteWaitsForObjectReference(t *testing.T) {
	handler, auth, db, state := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	var assetID, objectID int64
	if err := db.Pool.QueryRow(ctx, `INSERT INTO assets (filename, path, type)
		VALUES ('target', '/target', 'image') RETURNING id`).Scan(&assetID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(ctx, `INSERT INTO objects (key, path, type, data)
		VALUES ('source', '/source', 'object', '{}') RETURNING id`).Scan(&objectID); err != nil {
		t.Fatal(err)
	}
	dependencies := store.NewDependencies(db.Queries(), store.NewDocuments(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), store.NewObjects(db.Pool, db.Queries()))
	state.Dependencies = service.NewDependenciesService(dependencies)
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	queries := db.Queries().WithTx(tx)
	if err := queries.LockRelationTarget(ctx, core.RelationTargetLockKey(core.RelationTargetAsset, assetID)); err != nil {
		t.Fatal(err)
	}
	if err := queries.InsertRelation(ctx, sqlc.InsertRelationParams{
		SourceType: core.RelationTargetObject, SourceID: objectID, FieldName: "image",
		TargetType: core.RelationTargetAsset, TargetID: assetID,
	}); err != nil {
		t.Fatal(err)
	}
	request := httptestRequest(t, http.MethodDelete, "/admin/api/v1/assets/"+itoa(int(assetID)), cookies, token, "", "")
	recorder := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		handler.ServeHTTP(recorder, request)
		close(done)
	}()
	select {
	case <-done:
		t.Fatalf("delete did not wait for reference: %d %s", recorder.Code, recorder.Body.String())
	case <-time.After(150 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	<-done
	if recorder.Code != http.StatusConflict {
		t.Fatalf("delete after reference = %d: %s", recorder.Code, recorder.Body.String())
	}
	if asset, err := db.Queries().GetAssetByID(ctx, assetID); err != nil || asset.ID != assetID {
		t.Fatalf("referenced asset was deleted: %+v, %v", asset, err)
	}
}
