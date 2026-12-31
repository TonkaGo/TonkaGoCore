package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

type storedSettings struct {
	SettingsStore
	rows []core.Setting
}

func (s storedSettings) List(context.Context) ([]core.Setting, error) { return s.rows, nil }

// A setting without a value shows the default that applies, also when the
// field was cleared.
func TestSettingDefaults(t *testing.T) {
	for stored, want := range map[string]struct {
		shown any
		value int
		set   bool
	}{
		"":     {shown: 10},
		"null": {shown: 10},
		"25":   {shown: 25.0, value: 25, set: true},
	} {
		store := storedSettings{}
		if stored != "" {
			store.rows = []core.Setting{{Key: "tree.page_size", Value: json.RawMessage(stored)}}
		}
		settings := NewSettingsService(store)
		catalog, err := settings.Catalog(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range catalog {
			if row["key"] == "tree.page_size" && row["value"] != want.shown {
				t.Errorf("%q shows %v", stored, row["value"])
			}
		}
		if value, set := settings.IntOf(t.Context(), "tree.page_size"); value != want.value || set != want.set {
			t.Errorf("%q = %d %t", stored, value, set)
		}
	}
}
