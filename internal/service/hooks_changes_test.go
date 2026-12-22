package service

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestChangedData(t *testing.T) {
	before := editableValues([]core.DocumentEditable{
		{Name: "title", Data: json.RawMessage(`{"text": "A", "level": 1}`)},
		{Name: "intro", Data: json.RawMessage(`"x"`)},
		{Name: "gone", Data: json.RawMessage(`1`)},
	})
	after := editableValues([]core.DocumentEditable{
		{Name: "title", Data: json.RawMessage(`{"level":1,"text":"A"}`)}, // same, other order
		{Name: "intro", Data: json.RawMessage(`"y"`)},
		{Name: "new", Data: json.RawMessage(`true`)},
	})
	got := changedData(before, after)
	if want := []string{"gone", "intro", "new"}; !reflect.DeepEqual(got["changes"], want) {
		t.Fatalf("changes = %v, want %v", got["changes"], want)
	}
	if changedData(map[string]any{"a": 1.0}, map[string]any{"a": 1}) != nil {
		t.Fatal("equal values reported as changed")
	}
	if movedData("/a", "/a") != nil || movedData("/a", "/b")["old_path"] != "/a" {
		t.Fatal("movedData wrong")
	}
}
