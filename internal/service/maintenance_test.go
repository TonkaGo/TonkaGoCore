package service

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestMaintenanceScopes(t *testing.T) {
	ctx, store := t.Context(), &memorySettings{rows: map[string]json.RawMessage{}}
	s, admin := NewMaintenanceService(store), core.UserAccess{IsAdmin: true}
	if s.Active(ctx, 1) != nil || (*MaintenanceService)(nil).Active(ctx, 1) != nil {
		t.Fatal("locked without a setting")
	}
	save := func(m Maintenance) {
		t.Helper()
		if err := s.Save(ctx, admin, m); err != nil {
			t.Fatal(err)
		}
	}
	save(Maintenance{SiteID: 2, Enabled: true, Texts: map[string]MaintenanceText{"de": {Title: " Umbau ", Text: "a\r\nb"}, "fr": {}}})
	if s.Active(ctx, 1) != nil {
		t.Fatal("another website is locked")
	}
	got := s.Active(ctx, 2)
	if got == nil || got.Texts["de"] != (MaintenanceText{Title: "Umbau", Text: "a\nb"}) || len(got.Texts) != 1 {
		t.Fatalf("lock = %+v", got)
	}
	save(Maintenance{Enabled: true})
	if got := s.Active(ctx, 1); got == nil || got.SiteID != 0 {
		t.Fatalf("lock for all = %+v", got)
	}
	if got := s.Active(ctx, 2); got.SiteID != 2 {
		t.Fatal("the website's own texts must win")
	}
	// The command line keeps the texts.
	end := time.Now().Add(time.Hour)
	if err := s.Switch(ctx, 0, false, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Switch(ctx, 2, true, &end); err != nil {
		t.Fatal(err)
	}
	if got := s.Active(ctx, 2); got.Texts["de"].Title != "Umbau" || !got.Until.Equal(end) || s.Active(ctx, 1) != nil {
		t.Fatalf("after switch = %+v", got)
	}
}

func TestMaintenanceKeepsStateOnReadError(t *testing.T) {
	store := &memorySettings{rows: map[string]json.RawMessage{"maintenance.0": json.RawMessage(`{"enabled":true}`)}}
	s := NewMaintenanceService(store)
	if s.Active(t.Context(), 1) == nil {
		t.Fatal("not locked")
	}
	store.err, s.loaded = errors.New("database is gone"), time.Time{}
	if s.Active(t.Context(), 1) == nil {
		t.Fatal("a failed read opened the website")
	}
}

func TestMaintenanceRightsAndValidation(t *testing.T) {
	store := &memorySettings{rows: map[string]json.RawMessage{}}
	s := NewMaintenanceService(store)
	limited := core.UserAccess{
		GlobalPermissions: map[string]bool{PermissionSettingsManage: true},
		Sites:             &core.SitePolicy{Permissions: map[string][]int64{PermissionSettingsManage: {7}}, Roles: map[int64]map[int64]bool{7: {2: true}}, Roots: []core.SiteBoundary{{ID: 2, Path: "/two"}, {ID: 3, Path: "/three"}}},
	}
	for name, test := range map[string]struct {
		access core.UserAccess
		site   int64
		allow  bool
	}{
		"no permission": {core.UserAccess{}, 2, false},
		"own website":   {limited, 2, true},
		"other website": {limited, 3, false},
		"all websites":  {limited, 0, false},
	} {
		err := s.Save(t.Context(), test.access, Maintenance{SiteID: test.site})
		if test.allow != (err == nil) || (err != nil && !errors.Is(err, core.ErrForbidden)) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, texts := range map[string]map[string]MaintenanceText{
		"language":   {"../de": {Title: "x"}},
		"long title": {"de": {Title: strings.Repeat("ä", maintenanceMaxTitle+1)}},
		"long text":  {"de": {Text: strings.Repeat("ä", maintenanceMaxText+1)}},
		"line break": {"de": {Title: "a\nb"}},
		"control":    {"de": {Text: "a\x00b"}},
	} {
		var invalid *ValidationError
		if err := s.Save(t.Context(), core.UserAccess{IsAdmin: true}, Maintenance{Texts: texts}); !errors.As(err, &invalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
