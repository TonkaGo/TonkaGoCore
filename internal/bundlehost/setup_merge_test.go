package bundlehost

import (
	"encoding/json"
	"testing"
)

func TestAddMissingFieldsKeepsTheDecisionOnInheritance(t *testing.T) {
	wanted := json.RawMessage(`{"allow_inheritance":true,"fields":[{"name":"title","type":"input"}]}`)
	for name, item := range map[string]struct {
		stored           string
		changed, inherit bool
	}{
		"no decision": {`{"fields":[{"name":"title","type":"input"}]}`, true, true},
		"refused":     {`{"allow_inheritance":false,"fields":[{"name":"title","type":"input"}]}`, false, false},
		"allowed":     {`{"allow_inheritance":true,"fields":[{"name":"title","type":"input"}]}`, false, true},
	} {
		merged, changed, err := addMissingFields(json.RawMessage(item.stored), wanted)
		var got struct {
			AllowInheritance bool              `json:"allow_inheritance"`
			Fields           []json.RawMessage `json:"fields"`
		}
		if err == nil {
			err = json.Unmarshal(merged, &got)
		}
		if err != nil || changed != item.changed || got.AllowInheritance != item.inherit || len(got.Fields) != 1 {
			t.Errorf("%s: %s changed=%v err=%v", name, merged, changed, err)
		}
	}
}
