package fields

import (
	"bytes"
	"encoding/json"
	"testing"
)

func parseDefinitionJSON(t *testing.T, raw string) ClassDefinition {
	t.Helper()
	var decoded any
	decoder := json.NewDecoder(bytes.NewReader([]byte(raw)))
	decoder.UseNumber()
	if err := decoder.Decode(&decoded); err != nil {
		t.Fatal(err)
	}
	definition, err := ParseClassDefinition(decoded)
	if err != nil {
		t.Fatal(err)
	}
	return definition
}

func TestMaxItemsParsingAndValidation(t *testing.T) {
	definition := parseDefinitionJSON(t, `{"name":"C","fields":[
		{"name":"rels","type":"relations","max_items":2},
		{"name":"pics","type":"assets","max_items":1}
	]}`)
	if len(definition.Fields) != 2 || definition.Fields[0].MaxItems != 2 || definition.Fields[1].MaxItems != 1 {
		t.Fatalf("max_items not parsed: %+v", definition.Fields)
	}
	ref := func(id string) map[string]any { return map[string]any{"type": "object", "id": json.Number(id)} }
	if _, code := validateRelationsField(&definition.Fields[0], []any{ref("1"), ref("2"), ref("3")}); code != "too_many" {
		t.Fatalf("relations over cap code = %q, want too_many", code)
	}
	if _, code := validateRelationsField(&definition.Fields[0], []any{ref("1"), ref("2")}); code != "" {
		t.Fatalf("relations at cap code = %q, want empty", code)
	}
	if _, code := validateAssetsField(&definition.Fields[1], []any{json.Number("1"), json.Number("2")}); code != "too_many" {
		t.Fatalf("assets over cap code = %q, want too_many", code)
	}
	var decoded any
	decoder := json.NewDecoder(bytes.NewReader([]byte(`{"name":"C","fields":[{"name":"x","type":"input","max_items":2}]}`)))
	decoder.UseNumber()
	if err := decoder.Decode(&decoded); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseClassDefinition(decoded); err == nil {
		t.Fatal("max_items on a non-multi field accepted")
	}
}
