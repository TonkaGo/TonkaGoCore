package bootstrap

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

type keepDays struct {
	service.SettingsStore
	value string
}

func (k keepDays) List(context.Context) ([]core.Setting, error) {
	if k.value == "" {
		return nil, nil
	}
	return []core.Setting{{Key: "recyclebin.keep_days", Value: json.RawMessage(k.value)}}, nil
}

// The number from the settings counts; without a valid one it is 30 days,
// never an empty trash.
func TestRecycleBinDays(t *testing.T) {
	for value, want := range map[string]int{"": 30, "null": 30, `"x"`: 30, "-1": 30, "0": 0, "90": 90, "99999": 3650} {
		if days := recycleBinDays(t.Context(), service.NewSettingsService(keepDays{value: value})); days != want {
			t.Errorf("%q = %d days, want %d", value, days, want)
		}
	}
}
