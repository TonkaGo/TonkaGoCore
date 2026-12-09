package core

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestParseBlockEditableData(t *testing.T) {
	for _, raw := range []json.RawMessage{
		[]byte(`{"items":["first","second_2"]}`),
		[]byte(`"{\"items\":[\"first\",\"second_2\"]}"`),
	} {
		got, err := ParseBlockEditableData(raw)
		if err != nil {
			t.Fatalf("ParseBlockEditableData(%s): %v", raw, err)
		}
		if !reflect.DeepEqual(got, []string{"first", "second_2"}) {
			t.Fatalf("items = %#v", got)
		}
	}
}

func TestParseBlockEditableDataRejectsInvalidItems(t *testing.T) {
	for _, raw := range []string{
		`{}`,
		`{"items":null}`,
		`{"items":["same","same"]}`,
		`{"items":["not.valid"]}`,
		`{"items":["ok"],"unknown":true}`,
		`{"items":["ok"]} {"items":[]}`,
	} {
		if _, err := ParseBlockEditableData([]byte(raw)); err == nil {
			t.Errorf("ParseBlockEditableData(%s) succeeded", raw)
		}
	}
}
