package bundlehost

import (
	"encoding/json"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
)

// A layout has to name every field, so new fields are added there too.
func TestAddMissingFieldsToLayout(t *testing.T) {
	stored := json.RawMessage(`{"fields":[{"name":"a","type":"input"}],"layout":[{"type":"panel","title":"P","children":[{"type":"field","field":"a"}]}]}`)
	wanted := json.RawMessage(`{"fields":[{"name":"a","type":"input"},{"name":"b","type":"email"}]}`)
	merged, changed, err := addMissingFields(stored, wanted)
	if err != nil || !changed {
		t.Fatal(changed, err)
	}
	var value any
	if err := json.Unmarshal(merged, &value); err != nil {
		t.Fatal(err)
	}
	definition, err := fields.ParseClassDefinition(value)
	if err != nil {
		t.Fatal(err)
	}
	if len(definition.Layout) != 2 || definition.Layout[0].Title != "P" || definition.Layout[1].Field != "b" {
		t.Errorf("layout = %+v", definition.Layout)
	}
	if _, changed, err := addMissingFields(merged, wanted); err != nil || changed {
		t.Error("a second run changes the class", err)
	}
}
