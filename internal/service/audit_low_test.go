package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/search"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// hiddenAccess may see everything except /hidden.
func hiddenAccess() core.UserAccess {
	access := core.UserAccess{}
	for _, kind := range []core.ElementType{core.ElementAsset, core.ElementObject, core.ElementDocument} {
		access.Workspaces = append(access.Workspaces,
			core.WorkspaceGrant{RoleID: 1, ElementType: kind, PathPrefix: "/", Rights: core.PathRights{List: true, View: true}},
			core.WorkspaceGrant{RoleID: 1, ElementType: kind, PathPrefix: "/hidden", Rights: core.PathRights{}})
	}
	return access
}

func TestEmailCodeCooldown(t *testing.T) {
	db := dbtest.New(t)
	var userID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO users (username, email, password_hash, display_name) VALUES ('otp', 'otp@example.com', 'x', 'Otp') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	security := NewSecurityService(store.NewSecurity(db.Queries()), nil)
	code, err := security.BeginEmailOTP(db.Ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := security.BeginEmailOTP(db.Ctx, userID); !errors.Is(err, ErrEmailOTPThrottled) {
		t.Fatalf("second code at once: %v", err)
	}
	// Using up the attempts must not lift the cooldown.
	for range emailOTPMaxTries {
		_ = security.VerifyEmailOTP(db.Ctx, userID, "0000000000")
	}
	if err := security.VerifyEmailOTP(db.Ctx, userID, code); err == nil {
		t.Fatal("code accepted after the attempts were used up")
	}
	if _, err := security.BeginEmailOTP(db.Ctx, userID); !errors.Is(err, ErrEmailOTPThrottled) {
		t.Fatalf("code after used up attempts: %v", err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `UPDATE login_challenges SET created_at = now() - interval '61 seconds'`); err != nil {
		t.Fatal(err)
	}
	if code, err = security.BeginEmailOTP(db.Ctx, userID); err != nil {
		t.Fatalf("code after the cooldown: %v", err)
	}
	if err := security.VerifyEmailOTP(db.Ctx, userID, code); err != nil {
		t.Fatal(err)
	}
	// After a login the next one gets its code without waiting.
	if _, err := security.BeginEmailOTP(db.Ctx, userID); err != nil {
		t.Fatal(err)
	}
}

func TestElementSearchSkipsHiddenRows(t *testing.T) {
	db := dbtest.New(t)
	for i := range 120 {
		name := fmt.Sprintf("needle-%03d", i)
		if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO objects (key, path, type, data) VALUES ($1, $2, 'folder', '{}')`, name, "/hidden/"+name); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO assets (filename, path, type) VALUES ($1, $2, 'image')`, name, "/hidden/"+name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO objects (key, path, type, data) VALUES ('needle', '/open/needle', 'folder', '{}')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO assets (filename, path, type) VALUES ('needle', '/open/needle', 'image')`); err != nil {
		t.Fatal(err)
	}
	q := db.Queries()
	objects := NewObjectService(store.NewObjects(db.Pool, q), store.NewVersions(q), store.NewObjectClasses(q))
	assets := &AssetService{assets: store.NewAssets(db.Pool, q)}
	for term, want := range map[string]int{"needle": 1, "n%e": 0, "n_edle": 0} {
		found, err := objects.Search(db.Ctx, hiddenAccess(), term)
		if err != nil || len(found.Objects) != want {
			t.Errorf("objects %q = %d, %v, want %d", term, len(found.Objects), err, want)
		}
		files, err := assets.Search(db.Ctx, hiddenAccess(), term)
		if err != nil || len(files) != want {
			t.Errorf("assets %q = %d, %v, want %d", term, len(files), err, want)
		}
	}
}

type pagedIndex struct {
	search.Engine
	hits []search.Hit
}

func (p pagedIndex) Search(_ context.Context, query search.Query) (search.Result, error) {
	first := min(query.Offset, len(p.hits))
	return search.Result{Hits: p.hits[first:min(first+query.Limit, len(p.hits))]}, nil
}

func TestQuickSearchIndexSkipsHiddenHits(t *testing.T) {
	db := dbtest.New(t)
	var hits []search.Hit
	add := func(name, path string) {
		var id int64
		if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (filename, path, type) VALUES ($1, $2, 'image') RETURNING id`, name, path).Scan(&id); err != nil {
			t.Fatal(err)
		}
		hits = append(hits, search.Hit{Kind: "asset", ID: id, Path: path})
	}
	for i := range 150 {
		add(fmt.Sprint("n", i), fmt.Sprint("/hidden/n", i))
	}
	add("n", "/open/n")
	quick := NewQuickSearchService(store.NewQuickSearch(db.Queries()), search.NewService(pagedIndex{hits: hits}))
	found, err := quick.Search(db.Ctx, hiddenAccess(), "n", 1)
	if err != nil || len(found) != 1 || found[0].Path != "/open/n" {
		t.Fatalf("hits = %v, %v", found, err)
	}
}

func TestVideoRenderSlots(t *testing.T) {
	service := testVideoService(&videoStoreStub{inserted: &core.VideoThumbnailConfig{Name: "hero", Width: 1280, Height: 720}})
	for range maxParallelRenders {
		service.slots <- struct{}{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	err := service.renderAll(ctx, renderRequest{assetID: 5, configName: "hero", variants: []int{-1}}, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("render without a free slot = %v", err)
	}
}

func TestBoundObjectKeepsDraftsAndLanguages(t *testing.T) {
	db := dbtest.New(t)
	q := db.Queries()
	classes := store.NewObjectClasses(q)
	if _, err := classes.Create(db.Ctx, core.NewObjectClass{Key: "member", Name: "Member", Definition: json.RawMessage(`{"name": "Member", "fields": [
		{"name": "bio", "type": "input", "localized": true}, {"name": "city", "type": "input"},
		{"name": "job", "type": "input"}, {"name": "secret", "type": "password"}]}`)}); err != nil {
		t.Fatal(err)
	}
	objects := NewObjectService(store.NewObjects(db.Pool, q), store.NewVersions(q), classes)
	bio := map[string]any{"de": "Hallo", "en": "Hello"}
	created, err := objects.CreateSystemObject(db.Ctx, nil, "ada", "member", map[string]any{"bio": bio, "city": "Bern", "job": "old", "secret": "geheim-123"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := objects.PublishSystemObject(db.Ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	before, err := LoadFlowObject(db.Ctx, objects, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	host := NewPageObjectCreator(objects, "de")
	if err := host.Update(db.Ctx, created.ID, map[string]any{"bio": bio, "city": "Bern", "job": "draft", "secret": ""}); err != nil {
		t.Fatal(err)
	}
	data, err := host.(site.WorkingObjectReader).WorkingData(db.Ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	data["city"] = "Chur"
	if err := host.Update(db.Ctx, created.ID, data); err != nil {
		t.Fatal(err)
	}
	after, err := LoadFlowObject(db.Ctx, objects, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Data["city"] != "Chur" || after.Data["job"] != "draft" || fmt.Sprint(after.Data["bio"]) != fmt.Sprint(bio) ||
		after.Data["secret"] == nil || after.Data["secret"] != before.Data["secret"] {
		t.Fatalf("after = %v, before = %v", after.Data, before.Data)
	}
}
