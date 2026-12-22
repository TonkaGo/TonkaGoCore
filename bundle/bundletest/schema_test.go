package bundletest

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
)

func TestCheckSchema(t *testing.T) {
	good := json.RawMessage(`{"fields":[{"name":"title","type":"input"}]}`)
	bad := json.RawMessage(`{"fields":[{"name":"kind","type":"select"}]}`)
	schema := bundle.Schema{
		Classes:          []bundle.SchemaClass{{Key: "good", Name: "Good", Definition: good}, {Key: "wrong", Name: "Wrong", Definition: bad}, {Key: "label", Name: "Two words", Definition: good}},
		FieldCollections: []bundle.SchemaCollection{{Key: "rows", Fields: good}, {Key: "broken", Fields: json.RawMessage(`{`)}},
	}
	err := CheckSchema(schema)
	if err == nil || !strings.Contains(err.Error(), "class wrong") || !strings.Contains(err.Error(), "Two words") || !strings.Contains(err.Error(), "field collection broken") || strings.Contains(err.Error(), "good") {
		t.Fatalf("problems = %v", err)
	}
}
