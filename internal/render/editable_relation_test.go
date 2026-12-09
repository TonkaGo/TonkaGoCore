package render

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

func TestRelationMarkerAndValue(t *testing.T) {
	row := core.DocumentEditable{Name: "ref", Type: core.EditableTypeRelation, Data: json.RawMessage(`"{\"value\":{\"type\":\"document\",\"id\":9}}"`)}
	view := NewDocumentView(context.Background(), []core.DocumentEditable{row}, nil, nil, nil, true, nil)
	value, err := view.RelationValue("ref")
	if err != nil || value == nil || value.ID != 9 || value.Type != "document" {
		t.Fatalf("value: %+v, %v", value, err)
	}
	marker, err := view.Relation("ref")
	if err != nil || !strings.Contains(string(marker), `data-tonkago-type="core/relation"`) || !strings.Contains(string(marker), `&#34;document&#34;`) {
		t.Fatalf("marker: %s, %v", marker, err)
	}
	view.editmode = false
	marker, err = view.Relation("ref")
	if err != nil || marker != "" {
		t.Fatalf("public marker: %s, %v", marker, err)
	}
}
