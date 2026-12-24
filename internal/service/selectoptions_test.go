package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

type fakeSelectOptionStore struct {
	lists map[string]store.SelectOption
}

func (f *fakeSelectOptionStore) List(_ context.Context) ([]store.SelectOption, error) {
	out := make([]store.SelectOption, 0, len(f.lists))
	for _, list := range f.lists {
		out = append(out, list)
	}
	return out, nil
}

func (f *fakeSelectOptionStore) Get(_ context.Context, key string) (*store.SelectOption, error) {
	if list, ok := f.lists[key]; ok {
		return &list, nil
	}
	return nil, nil
}

func (f *fakeSelectOptionStore) Create(_ context.Context, key, title, groupName string, adminOnly bool, optionsJSON json.RawMessage, sourceClassKey, sourceField string, sourceFilter json.RawMessage) (store.SelectOption, error) {
	if _, exists := f.lists[key]; exists {
		return store.SelectOption{}, core.ErrConflict
	}
	list := store.SelectOption{Key: key, Title: title, GroupName: groupName, AdminOnly: adminOnly, Options: optionsJSON, SourceClassKey: sourceClassKey, SourceField: sourceField, SourceFilter: sourceFilter}
	f.lists[key] = list
	return list, nil
}

func (f *fakeSelectOptionStore) Update(_ context.Context, key, title, groupName string, adminOnly bool, optionsJSON json.RawMessage, sourceClassKey, sourceField string, sourceFilter json.RawMessage) (store.SelectOption, error) {
	if _, exists := f.lists[key]; !exists {
		return store.SelectOption{}, core.ErrNotFound
	}
	list := store.SelectOption{Key: key, Title: title, GroupName: groupName, AdminOnly: adminOnly, Options: optionsJSON, SourceClassKey: sourceClassKey, SourceField: sourceField, SourceFilter: sourceFilter}
	f.lists[key] = list
	return list, nil
}

func (f *fakeSelectOptionStore) Delete(_ context.Context, key string) error {
	if _, exists := f.lists[key]; !exists {
		return core.ErrNotFound
	}
	delete(f.lists, key)
	return nil
}

func TestSelectOptionServiceValidation(t *testing.T) {
	svc := NewSelectOptionService(&fakeSelectOptionStore{lists: map[string]store.SelectOption{}})
	access := core.UserAccess{GlobalPermissions: map[string]bool{PermissionClassesManage: true}}

	valid := json.RawMessage(`[{"value":"invoice","label":"Rechnung"},{"value":"prepay","label":"Vorauskasse"}]`)
	created, err := svc.Create(context.Background(), access, "Shop_Providers", "Zahlungsarten", "Shop", true, valid, "", "", json.RawMessage("{}"))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.GroupName != "Shop" || !created.AdminOnly {
		t.Fatalf("meta = %q/%v, want Shop/true", created.GroupName, created.AdminOnly)
	}
	if created.Key != "shop_providers" {
		t.Fatalf("key = %q, want normalized lowercase", created.Key)
	}

	values := svc.ValuesFor(context.Background(), "shop_providers")
	if len(values) != 2 || values[0] != "invoice" || values[1] != "prepay" {
		t.Fatalf("values = %v", values)
	}
	if got := svc.ValuesFor(context.Background(), "missing"); got != nil {
		t.Fatalf("missing list values = %v, want nil", got)
	}

	dup := json.RawMessage(`[{"value":"a","label":"A"},{"value":"a","label":"Again"}]`)
	if _, err := svc.Create(context.Background(), access, "dupes", "", "", false, dup, "", "", json.RawMessage("{}")); err == nil {
		t.Fatal("duplicate values must be refused")
	}
	empty := json.RawMessage(`[]`)
	if _, err := svc.Create(context.Background(), access, "empty_list", "", "", false, empty, "", "", json.RawMessage("{}")); err == nil {
		t.Fatal("empty list must be refused")
	}
	blank := json.RawMessage(`[{"value":"","label":"X"}]`)
	if _, err := svc.Create(context.Background(), access, "blank_value", "", "", false, blank, "", "", json.RawMessage("{}")); err == nil {
		t.Fatal("blank value must be refused")
	}
	if _, err := svc.Create(context.Background(), access, "Bad Key!", "", "", false, valid, "", "", json.RawMessage("{}")); err == nil {
		t.Fatal("invalid key must be refused")
	}
	noPerm := core.UserAccess{}
	if _, err := svc.Create(context.Background(), noPerm, "x_list", "", "", false, valid, "", "", json.RawMessage("{}")); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("no-permission err = %v, want ErrForbidden", err)
	}
}
