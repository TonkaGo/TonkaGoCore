package service_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

const filterClass = `{"allow_inheritance":true,"fields":[
	{"name":"title","type":"input","localized":true},
	{"name":"sku","type":"input"},
	{"name":"price","type":"number"},
	{"name":"active","type":"checkbox"},
	{"name":"launch","type":"date"},
	{"name":"colours","type":"multiselect","options":["red","blue"]},
	{"name":"secret","type":"password"},
	{"name":"fixed","type":"input","locked":true}
]}`

// The same conditions must select the same objects on both query paths:
// plain objects (page selected in SQL) and classes with inherited ones.
func TestObjectGridConditions(t *testing.T) {
	for _, inherited := range []bool{false, true} {
		t.Run(fmt.Sprintf("inherited=%v", inherited), func(t *testing.T) {
			f := newFixtures(t)
			ctx := t.Context()
			mustClass(t, f, "FilterItem", filterClass)
			a := mustCreateObject(t, f, "item-a", "FilterItem", `{"title":{"de":"Zelt 100%","en":"Tent"},"sku":"A_1","price":10,"active":true,"launch":"2026-01-05","colours":["red"],"secret":"Geheim-12345"}`)
			b := mustCreateObject(t, f, "item-b", "FilterItem", `{"title":{"de":"Rucksack"},"sku":"AX1","price":9.5,"active":false,"launch":"2026-03-01","colours":["blue","red"]}`)
			c := mustCreateObject(t, f, "item-c", "FilterItem", `{"title":{"de":""}}`)
			all := []int64{a.ID, b.ID, c.ID}
			if inherited {
				f.objects.EnableInheritanceWrites()
				child, err := f.objects.CreateInheritedObject(ctx, adminAccess(), f.userID, a.ID, "child", map[string]any{"price": json.Number("50")}, 0)
				if err != nil {
					t.Fatal(err)
				}
				all = append(all, child.ID)
			}
			child := all[len(all)-1]
			with := func(ids ...int64) []int64 {
				if inherited && slices.Contains(ids, a.ID) {
					ids = append(ids, child)
				}
				slices.Sort(ids)
				return ids
			}
			for _, test := range []struct {
				condition core.GridCondition
				want      []int64
			}{
				{core.GridCondition{Field: "title", Op: "contains", Value: "100%", Language: "de"}, with(a.ID)},
				{core.GridCondition{Field: "title", Op: "contains", Value: "zelt", Language: "en"}, nil},
				{core.GridCondition{Field: "title", Op: "empty", Language: "en"}, []int64{b.ID, c.ID}},
				{core.GridCondition{Field: "title", Op: "not_empty", Language: "de"}, with(a.ID, b.ID)},
				{core.GridCondition{Field: "sku", Op: "contains", Value: "a_1"}, with(a.ID)},
				{core.GridCondition{Field: "sku", Op: "not_equals", Value: "A_1"}, []int64{b.ID, c.ID}},
				{core.GridCondition{Field: "price", Op: "max", Value: "10"}, []int64{a.ID, b.ID}},
				{core.GridCondition{Field: "active", Op: "equals", Value: "false"}, []int64{b.ID, c.ID}},
				{core.GridCondition{Field: "launch", Op: "min", Value: "2026-03-01"}, []int64{b.ID}},
				{core.GridCondition{Field: "launch", Op: "max", Value: "2026-01-05"}, with(a.ID)},
				{core.GridCondition{Field: "colours", Op: "contains", Value: "blue"}, []int64{b.ID}},
			} {
				for _, access := range []core.UserAccess{adminAccess(), objectViewer()} {
					page, err := f.objects.GridForStudio(ctx, access, core.ObjectGridFilter{ClassKey: "filteritem", Conditions: []core.GridCondition{test.condition}})
					if err != nil {
						t.Fatalf("%+v: %v", test.condition, err)
					}
					var got []int64
					for _, item := range page.Items {
						got = append(got, item.ID)
					}
					slices.Sort(got)
					if !slices.Equal(got, test.want) || page.Total != int64(len(test.want)) {
						t.Errorf("%+v (admin %v) = %v (total %d), want %v", test.condition, access.IsAdmin, got, page.Total, test.want)
					}
				}
			}
		})
	}
}

func objectViewer() core.UserAccess {
	return core.UserAccess{Workspaces: []core.WorkspaceGrant{
		{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/", Rights: core.PathRights{List: true, View: true}},
	}}
}

func TestObjectGridConditionsAreChecked(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "FilterItem", filterClass)
	long := strings.Repeat("x", 201)
	for name, filter := range map[string]core.ObjectGridFilter{
		"no class":        {Conditions: []core.GridCondition{{Field: "sku", Op: "empty"}}},
		"unknown field":   {ClassKey: "filteritem", Conditions: []core.GridCondition{{Field: "nope", Op: "empty"}}},
		"password":        {ClassKey: "filteritem", Conditions: []core.GridCondition{{Field: "secret", Op: "contains", Value: "$argon2"}}},
		"password empty":  {ClassKey: "filteritem", Conditions: []core.GridCondition{{Field: "secret", Op: "empty"}}},
		"unknown op":      {ClassKey: "filteritem", Conditions: []core.GridCondition{{Field: "sku", Op: "= '' OR 1=1 --", Value: "x"}}},
		"text as number":  {ClassKey: "filteritem", Conditions: []core.GridCondition{{Field: "price", Op: "min", Value: "1e999"}}},
		"wrong date":      {ClassKey: "filteritem", Conditions: []core.GridCondition{{Field: "launch", Op: "min", Value: "2026-02-31"}}},
		"no language":     {ClassKey: "filteritem", Conditions: []core.GridCondition{{Field: "title", Op: "empty"}}},
		"long value":      {ClassKey: "filteritem", Conditions: []core.GridCondition{{Field: "sku", Op: "contains", Value: long}}},
		"zero byte":       {ClassKey: "filteritem", Conditions: []core.GridCondition{{Field: "sku", Op: "contains", Value: "a\x00b"}}},
		"many conditions": {ClassKey: "filteritem", Conditions: slices.Repeat([]core.GridCondition{{Field: "sku", Op: "empty"}}, 11)},
	} {
		if _, err := f.objects.GridForStudio(ctx, adminAccess(), filter); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s: grid = %v, want ErrInvalid", name, err)
		}
		// The export uses the listing directly and needs the same check.
		if _, err := f.objects.ExportObjectsCSV(ctx, adminAccess(), filter, []string{"key"}); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s: export = %v, want ErrInvalid", name, err)
		}
	}
}

func TestBulkSetField(t *testing.T) {
	f := newFixtures(t)
	ctx := service.WithStudioWrite(t.Context(), false)
	mustClass(t, f, "FilterItem", filterClass)
	a := mustCreateObject(t, f, "bulk-a", "FilterItem", `{"title":{"de":"Zelt","en":"Tent"},"sku":"A","price":10}`)
	// matches compares the newest version with the expected fields.
	matches := func(id int64, want string) {
		t.Helper()
		var snapshot string
		var equal bool
		if err := f.db.Pool.QueryRow(ctx, `SELECT snapshot::text, snapshot @> $2::jsonb AND snapshot->'title' = $2::jsonb->'title'
			FROM versions WHERE element_type = 'object' AND element_id = $1 ORDER BY version_number DESC LIMIT 1`, id, want).Scan(&snapshot, &equal); err != nil {
			t.Fatal(err)
		}
		if !equal {
			t.Fatalf("data = %s, want %s", snapshot, want)
		}
	}
	if err := f.objects.SetField(ctx, adminAccess(), f.userID, a.ID, "title", "de", "Kuppelzelt"); err != nil {
		t.Fatal(err)
	}
	if err := f.objects.SetField(ctx, adminAccess(), f.userID, a.ID, "price", "", json.Number("12.5")); err != nil {
		t.Fatal(err)
	}
	if err := f.objects.SetField(ctx, adminAccess(), f.userID, a.ID, "sku", "", ""); err != nil {
		t.Fatal(err)
	}
	matches(a.ID, `{"title":{"de":"Kuppelzelt","en":"Tent"},"price":12.5}`)
	for name, err := range map[string]error{
		"locked":      f.objects.SetField(ctx, adminAccess(), f.userID, a.ID, "fixed", "", "x"),
		"password":    f.objects.SetField(ctx, adminAccess(), f.userID, a.ID, "secret", "", "x"),
		"list":        f.objects.SetField(ctx, adminAccess(), f.userID, a.ID, "colours", "", "red"),
		"unknown":     f.objects.SetField(ctx, adminAccess(), f.userID, a.ID, "nope", "", "x"),
		"no language": f.objects.SetField(ctx, adminAccess(), f.userID, a.ID, "title", "", "x"),
	} {
		if !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s = %v, want ErrInvalid", name, err)
		}
	}
	if err := f.objects.SetField(ctx, adminAccess(), f.userID, a.ID, "price", "", "abc"); err == nil {
		t.Error("text was accepted for a number")
	}
	if err := f.objects.SetField(ctx, objectViewer(), f.userID, a.ID, "sku", "", "x"); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("viewer = %v, want ErrForbidden", err)
	}
	if err := f.objects.SetPublished(ctx, objectViewer(), f.userID, a.ID, true); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("viewer publish = %v, want ErrForbidden", err)
	}

	// An inherited object stores only the changed language itself.
	f.objects.EnableInheritanceWrites()
	child, err := f.objects.CreateInheritedObject(ctx, adminAccess(), f.userID, a.ID, "child", map[string]any{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.objects.SetField(ctx, adminAccess(), f.userID, child.ID, "title", "en", "Dome tent"); err != nil {
		t.Fatal(err)
	}
	matches(child.ID, `{"title":{"en":"Dome tent"}}`)
	if err := f.objects.SetPublished(ctx, adminAccess(), f.userID, a.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := f.objects.SetPublished(ctx, adminAccess(), f.userID, child.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := f.objects.SetPublished(ctx, adminAccess(), f.userID, child.ID, false); err != nil {
		t.Fatal(err)
	}
}

func TestGridFiltersPerUser(t *testing.T) {
	db := dbtest.New(t)
	svc := service.NewGridFiltersService(store.NewUserGridFilters(db.Queries()))
	var alice, bob int64
	for name, dst := range map[string]*int64{"alice": &alice, "bob": &bob} {
		if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO users (username,email,password_hash,display_name) VALUES ($1,$1||'@example.test','x',$1) RETURNING id`, name).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	first, err := svc.Save(db.Ctx, alice, "object", "  Ohne Preis ", json.RawMessage(`{"q":"a"}`))
	if err != nil || first.Name != "Ohne Preis" {
		t.Fatalf("save = %+v, %v", first, err)
	}
	again, err := svc.Save(db.Ctx, alice, "object", "Ohne Preis", json.RawMessage(`{"q":"b"}`))
	if err != nil || again.ID != first.ID || !strings.Contains(string(again.Filter), `"b"`) {
		t.Fatalf("replace = %+v, %v", again, err)
	}
	if err := svc.Delete(db.Ctx, bob, first.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("foreign delete = %v", err)
	}
	if filters, err := svc.List(db.Ctx, bob); err != nil || len(filters) != 0 {
		t.Fatalf("bob sees %v, %v", filters, err)
	}
	for name, err := range map[string]error{
		"grid":    saveError(svc.Save(db.Ctx, alice, "user", "x", json.RawMessage(`{}`))),
		"name":    saveError(svc.Save(db.Ctx, alice, "object", " ", json.RawMessage(`{}`))),
		"control": saveError(svc.Save(db.Ctx, alice, "object", "a\nb", json.RawMessage(`{}`))),
		"list":    saveError(svc.Save(db.Ctx, alice, "object", "x", json.RawMessage(`[]`))),
		"null":    saveError(svc.Save(db.Ctx, alice, "object", "x", json.RawMessage(`null`))),
		"large":   saveError(svc.Save(db.Ctx, alice, "object", "x", json.RawMessage(`{"q":"`+strings.Repeat("x", 9000)+`"}`))),
	} {
		if !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s = %v, want ErrInvalid", name, err)
		}
	}
	for i := range 49 {
		if _, err := svc.Save(db.Ctx, alice, "object", fmt.Sprintf("f%d", i), json.RawMessage(`{}`)); err != nil {
			t.Fatal(err)
		}
	}
	if err := saveError(svc.Save(db.Ctx, alice, "object", "one more", json.RawMessage(`{}`))); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("limit = %v", err)
	}
	if err := saveError(svc.Save(db.Ctx, alice, "object", "f0", json.RawMessage(`{"q":"x"}`))); err != nil {
		t.Fatalf("replace at the limit = %v", err)
	}
}

func saveError(_ core.GridFilter, err error) error { return err }
