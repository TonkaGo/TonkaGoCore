package core

import (
	"encoding/json"
	"testing"
)

func TestExtractContentReferences(t *testing.T) {
	editables := []DocumentEditable{
		{Name: "link", Type: "link", Data: json.RawMessage(`"document:12"`)},
		{Name: "file", Type: "link", Data: json.RawMessage(`"/asset/7"`)},
		{Name: "legacy", Type: "link", Data: json.RawMessage(`"/_tonkago/document/12"`)},
		{Name: "text", Type: "wysiwyg", Data: json.RawMessage(`"<p><a data-ref=\"document:33\" href=\"/old/path\">x</a> <a href=\"/asset/9\">y</a> <a href=\"https://example.com\">z</a></p>"`)},
		{Name: "gallery", Type: "gallery", Data: json.RawMessage(`{"asset_ids":[4,5],"plain":"/document/notalink"}`)},
		{Name: "broken", Type: "link", Data: json.RawMessage(`"document:0"`)},
	}
	got := ExtractContentReferences(editables)
	want := []ContentReference{
		{FieldName: "link", TargetType: "document", TargetID: 12},
		{FieldName: "file", TargetType: "asset", TargetID: 7},
		{FieldName: "legacy", TargetType: "document", TargetID: 12},
		{FieldName: "text", TargetType: "document", TargetID: 33},
		{FieldName: "text", TargetType: "asset", TargetID: 9},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d refs %+v, want %d", len(got), got, len(want))
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("ref %d: got %+v, want %+v", index, got[index], want[index])
		}
	}
}
