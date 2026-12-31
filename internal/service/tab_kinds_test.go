package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

type tabStore struct {
	UserAdminStore
	saved  []core.StoredTab
	active string
}

func (s *tabStore) SetOpenTabs(_ context.Context, _ int64, tabs []core.StoredTab, active string, _ bool) error {
	s.saved, s.active = tabs, active
	return nil
}

// A tab type that only the studio knows must not cost the user all tabs.
func TestSetOpenTabsAcceptsStudioTypes(t *testing.T) {
	store := &tabStore{}
	service := NewUserService(store, nil)
	access := core.UserAccess{UserID: 4}
	tabs := []core.StoredTab{}
	for _, kind := range []string{"profile", "eventlog", "notes", "website-settings", "type-of-tomorrow"} {
		tabs = append(tabs, core.StoredTab{Kind: kind, Ref: json.RawMessage("0"), Title: kind})
	}
	if err := service.SetOpenTabs(context.Background(), access, 4, tabs, "profile:0", true); err != nil || len(store.saved) != len(tabs) {
		t.Fatalf("saved %d tabs: %v", len(store.saved), err)
	}
	for _, kind := range []string{"", "Profile", "a b", "<script>", "../x"} {
		err := service.SetOpenTabs(context.Background(), access, 4, []core.StoredTab{{Kind: kind, Ref: json.RawMessage("0")}}, "", true)
		if !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%q: %v", kind, err)
		}
	}
}

// List pages have an empty reference, details a key. Both stay the active tab.
func TestSetOpenTabsKeepsActiveTextReference(t *testing.T) {
	store := &tabStore{}
	service := NewUserService(store, nil)
	tabs := []core.StoredTab{
		{Kind: "selectoptions", Ref: json.RawMessage(`""`)},
		{Kind: "language", Ref: json.RawMessage(`"de"`)},
	}
	for _, active := range []string{"selectoptions:", "language:de"} {
		if err := service.SetOpenTabs(context.Background(), core.UserAccess{UserID: 4}, 4, tabs, active, true); err != nil {
			t.Fatal(err)
		}
		if len(store.saved) != 2 || store.active != active {
			t.Errorf("%s: saved %d tabs, active %q", active, len(store.saved), store.active)
		}
	}
	for _, ref := range []string{"-1", "1.5", "null", "{}", "[]"} {
		err := service.SetOpenTabs(context.Background(), core.UserAccess{UserID: 4}, 4, []core.StoredTab{{Kind: "object", Ref: json.RawMessage(ref)}}, "", true)
		if !errors.Is(err, core.ErrInvalid) {
			t.Errorf("reference %s: %v", ref, err)
		}
	}
}

func TestSetOpenTabsKeepsPins(t *testing.T) {
	store := &tabStore{}
	tabs := []core.StoredTab{
		{Kind: "document", Ref: json.RawMessage("1"), Pinned: true},
		{Kind: "document", Ref: json.RawMessage("2")},
	}
	if err := NewUserService(store, nil).SetOpenTabs(context.Background(), core.UserAccess{UserID: 4}, 4, tabs, "", true); err != nil {
		t.Fatal(err)
	}
	if len(store.saved) != 2 || !store.saved[0].Pinned || store.saved[1].Pinned {
		t.Errorf("saved %+v", store.saved)
	}
}
