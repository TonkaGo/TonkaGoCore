package service

import (
	"errors"
	"reflect"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// TestGridPrefsPerUser: layouts are stored per user and grid, validated,
// de-duplicated and resettable.
func TestGridPrefsPerUser(t *testing.T) {
	db := dbtest.New(t)
	svc := NewGridPrefsService(store.NewUserGridPrefs(db.Queries()))
	var alice, bob int64
	for name, dst := range map[string]*int64{"alice": &alice, "bob": &bob} {
		if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO users (username,email,password_hash,display_name) VALUES ($1,$1||'@example.test','x',$1) RETURNING id`, name).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	got, err := svc.Set(db.Ctx, alice, "assets", []string{"filename", "size_bytes", "filename", "usage_storage"})
	if err != nil || !reflect.DeepEqual(got, []string{"filename", "size_bytes", "usage_storage"}) {
		t.Fatalf("set = %v, %v", got, err)
	}
	if _, err := svc.Set(db.Ctx, bob, "assets", []string{"filename"}); err != nil {
		t.Fatal(err)
	}
	all, err := svc.List(db.Ctx, alice)
	if err != nil || !reflect.DeepEqual(all["assets"], []string{"filename", "size_bytes", "usage_storage"}) || len(all) != 1 {
		t.Fatalf("alice grids = %v, %v", all, err)
	}
	if _, err := svc.Set(db.Ctx, alice, "Bad Key!", []string{"a"}); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("bad key = %v", err)
	}
	if _, err := svc.Set(db.Ctx, alice, "assets", nil); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("empty columns = %v", err)
	}
	if err := svc.Reset(db.Ctx, alice, "assets"); err != nil {
		t.Fatal(err)
	}
	if all, _ := svc.List(db.Ctx, alice); len(all) != 0 {
		t.Fatalf("after reset = %v", all)
	}
	if other, _ := svc.List(db.Ctx, bob); len(other["assets"]) != 1 {
		t.Fatalf("bob lost his layout: %v", other)
	}
}
