package core

import (
	"encoding/json"
	"testing"
)

func TestEditableRelations(t *testing.T) {
	tests := []struct {
		kind, data string
		count      int
		valid      bool
	}{
		{EditableTypeRelation, `{"value":null}`, 0, true},
		{EditableTypeRelation, `"{\"value\":{\"type\":\"asset\",\"id\":1}}"`, 1, true},
		{EditableTypeRelations, `{"values":[{"type":"document","id":4},{"type":"object","id":5}]}`, 2, true},
		{EditableTypeRelations, `{"values":[]}`, 0, true},
		{EditableTypeRelation, `{"value":{"type":"folder","id":1}}`, 0, false},
		{EditableTypeRelation, `{"value":{"type":"asset","id":"1"}}`, 0, false},
		{EditableTypeRelation, `{"value":{"type":"asset","id":0}}`, 0, false},
		{EditableTypeRelation, `{"value":null,"allowed":["asset"]}`, 0, false},
		{EditableTypeRelations, `{"values":null}`, 0, false},
		{EditableTypeRelations, `{"values":[{"type":"asset","id":1},{"type":"asset","id":1}]}`, 0, false},
	}
	for _, tt := range tests {
		values, err := EditableRelations(tt.kind, json.RawMessage(tt.data))
		if (err == nil) != tt.valid || (err == nil && len(values) != tt.count) {
			t.Errorf("%s %s: %v, %v", tt.kind, tt.data, values, err)
		}
	}
}
