package bundlehost

import (
	"encoding/json"
	"testing"
)

func TestAddMissingOptions(t *testing.T) {
	stored := json.RawMessage(`{"fields":[{"name":"kind","type":"select","title":"Own title","options":["a",{"value":"b","label":"Mine"}]},{"name":"list","type":"select","options_provider":"x"},{"name":"text","type":"input"}]}`)
	wanted := json.RawMessage(`{"fields":[{"name":"kind","type":"select","title":"Kind","options":["a","b","c"]},{"name":"list","type":"select","options":["z"]},{"name":"text","type":"select","options":["z"]}]}`)
	merged, changed, err := addMissingFields(stored, wanted)
	want := `{"fields":[{"name":"kind","options":["a",{"value":"b","label":"Mine"},"c"],"title":"Own title","type":"select"},{"name":"list","type":"select","options_provider":"x"},{"name":"text","type":"input"}]}`
	if err != nil || !changed || string(merged) != want {
		t.Fatalf("got %s, %v, %v", merged, changed, err)
	}
	if again, changed, err := addMissingFields(merged, wanted); err != nil || changed {
		t.Fatalf("the second run changed %s, %v", again, err)
	}
}
