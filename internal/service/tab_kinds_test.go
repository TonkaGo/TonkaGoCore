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
	saved []core.StoredTab
}

func (s *tabStore) SetOpenTabs(_ context.Context, _ int64, tabs []core.StoredTab, _ string, _ bool) error {
	s.saved = tabs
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
