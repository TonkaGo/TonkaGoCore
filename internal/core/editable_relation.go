package core

import (
	"encoding/json"
	"fmt"
)

const (
	EditableTypeRelation  = "core/relation"
	EditableTypeRelations = "core/relations"
)

type EditableRelation struct {
	Type string `json:"type"`
	ID   int64  `json:"id"`
}

// EditableRelations decodes a single or ordered multiple selection.
func EditableRelations(kind string, raw json.RawMessage) ([]EditableRelation, error) {
	var encoded string
	if json.Unmarshal(raw, &encoded) == nil {
		raw = json.RawMessage(encoded)
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(raw, &data); err != nil || len(data) != 1 {
		return nil, fmt.Errorf("expected a relation object")
	}
	key := "value"
	if kind == EditableTypeRelations {
		key = "values"
	} else if kind != EditableTypeRelation {
		return nil, fmt.Errorf("unknown relation editable type")
	}
	value, ok := data[key]
	if !ok {
		return nil, fmt.Errorf("missing %s", key)
	}
	var items []json.RawMessage
	if kind == EditableTypeRelation {
		if string(value) == "null" {
			return []EditableRelation{}, nil
		}
		items = []json.RawMessage{value}
	} else if json.Unmarshal(value, &items) != nil || items == nil {
		return nil, fmt.Errorf("values must be an array")
	}
	result := make([]EditableRelation, 0, len(items))
	seen := map[EditableRelation]bool{}
	for _, item := range items {
		var fields map[string]json.RawMessage
		var target EditableRelation
		if json.Unmarshal(item, &fields) != nil || len(fields) != 2 ||
			json.Unmarshal(fields["type"], &target.Type) != nil ||
			json.Unmarshal(fields["id"], &target.ID) != nil ||
			target.ID <= 0 || target.ID > 9007199254740991 ||
			(target.Type != ElementKindAsset && target.Type != ElementKindDocument && target.Type != ElementKindObject) ||
			seen[target] {
			return nil, fmt.Errorf("invalid or duplicate relation target")
		}
		seen[target] = true
		result = append(result, target)
	}
	return result, nil
}
