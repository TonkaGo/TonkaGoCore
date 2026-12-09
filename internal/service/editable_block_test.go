package service

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

func TestPruneInactiveBlockEditables(t *testing.T) {
	editables := []core.DocumentEditable{
		{Name: "sections", Type: core.EditableTypeBlock, Data: json.RawMessage(`{"items":["keep"]}`)},
		{Name: "sections:keep.heading", Type: "input", Data: json.RawMessage(`{"text":"Keep"}`)},
		{Name: "sections:remove.heading", Type: "input", Data: json.RawMessage(`{"text":"Remove"}`)},
		{Name: "outside", Type: "input", Data: json.RawMessage(`{"text":"Outside"}`)},
	}
	got, err := pruneInactiveBlockEditables(editables)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(got))
	for i := range got {
		names[i] = got[i].Name
	}
	if !reflect.DeepEqual(names, []string{"sections", "sections:keep.heading", "outside"}) {
		t.Fatalf("retained editables = %#v", names)
	}
}

func TestPruneInactiveBlockEditablesRejectsMalformedParent(t *testing.T) {
	_, err := pruneInactiveBlockEditables([]core.DocumentEditable{{
		Name: "sections", Type: core.EditableTypeBlock, Data: json.RawMessage(`{"items":["duplicate","duplicate"]}`),
	}})
	if err == nil {
		t.Fatal("expected invalid block data to fail")
	}
}
