package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

type maintenanceSettings struct {
	service.SettingsStore
	rows map[string]json.RawMessage
}

func (m maintenanceSettings) List(context.Context) ([]core.Setting, error) {
	var rows []core.Setting
	for key, value := range m.rows {
		rows = append(rows, core.Setting{Key: key, Value: value})
	}
	return rows, nil
}

func (m maintenanceSettings) Upsert(_ context.Context, key string, value json.RawMessage) error {
	m.rows[key] = value
	return nil
}

func TestMaintenanceCommand(t *testing.T) {
	maintenance := service.NewMaintenanceService(maintenanceSettings{rows: map[string]json.RawMessage{}})
	sites := []core.Site{{ID: 1, Key: "default"}, {ID: 2, Key: "shop"}}
	for _, test := range []struct{ args, want string }{
		{"status", "maintenance: all websites are open\n"},
		{"on --site shop --until 2026-12-31T18:00:00+01:00", "maintenance: shop locked for visitors, expected end 2026-12-31T17:00:00Z\n"},
		{"on", "maintenance: all websites locked for visitors\nmaintenance: shop locked for visitors, expected end 2026-12-31T17:00:00Z\n"},
		{"off --site shop", "maintenance: all websites locked for visitors\n"},
		{"off", "maintenance: all websites are open\n"},
	} {
		action, site, until, err := maintenanceArgs(strings.Fields(test.args))
		if err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		if err := runMaintenance(t.Context(), maintenance, sites, action, site, until, &out); err != nil || out.String() != test.want {
			t.Errorf("%s: %q %v", test.args, out.String(), err)
		}
	}
	for _, args := range []string{"", "now", "on --site", "on --until tomorrow", "off --until 2026-12-31T18:00:00Z", "status --site shop", "on --force yes"} {
		if _, _, _, err := maintenanceArgs(strings.Fields(args)); err == nil {
			t.Errorf("%q was accepted", args)
		}
	}
	if err := runMaintenance(t.Context(), maintenance, sites, "on", "unknown", nil, &strings.Builder{}); err == nil {
		t.Error("an unknown website was accepted")
	}
}
