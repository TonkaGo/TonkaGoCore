package core

import (
	"encoding/json"
	"strings"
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

func resolverFor(paths map[string]string) ReferenceResolver {
	return func(kind string, id int64) (string, bool) {
		url, ok := paths[CanonicalReference(kind, id)]
		return url, ok
	}
}

func TestNormalizeEditablesCanonicalizesAndResolvesAnchors(t *testing.T) {
	resolve := resolverFor(map[string]string{"document:12": "/neu/pfad", "asset:9": "/asset/9"})
	editables := []DocumentEditable{
		{Name: "link", Type: "link", Data: json.RawMessage(`"/document/12"`)},
		{Name: "text", Type: "wysiwyg", Data: json.RawMessage(`"<p><a href=\"/document/12\" title=\"t\">a</a> <a data-ref=\"asset:9\" href=\"/alt\">b</a> <a href=\"https://example.com\">c</a> <a data-ref=\"document:999\" href=\"/x\">d</a></p>"`)},
	}
	out, changed, err := NormalizeEditables(editables, resolve)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected changes")
	}
	if string(out[0].Data) != `"document:12"` {
		t.Fatalf("link value: %s", out[0].Data)
	}
	var html string
	if err := json.Unmarshal(out[1].Data, &html); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`data-ref="document:12" href="/neu/pfad"`,
		`data-ref="asset:9" href="/asset/9"`,
		`<a href="https://example.com">c</a>`,
		`<a data-ref="document:999" href="">d</a>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if strings.Contains(html, "/document/12") {
		t.Fatalf("legacy path left: %s", html)
	}
}

func TestNormalizeEditablesIsIdempotent(t *testing.T) {
	resolve := resolverFor(map[string]string{"document:12": "/neu"})
	first, _, err := NormalizeEditables([]DocumentEditable{{Name: "t", Type: "wysiwyg", Data: json.RawMessage(`"<a href=\"/document/12\">a</a>"`)}}, resolve)
	if err != nil {
		t.Fatal(err)
	}
	second, changed, err := NormalizeEditables(first, resolve)
	if err != nil {
		t.Fatal(err)
	}
	if changed || string(second[0].Data) != string(first[0].Data) {
		t.Fatalf("second pass changed: %s -> %s", first[0].Data, second[0].Data)
	}
}

func TestResolveLinkValuesRendersCurrentURL(t *testing.T) {
	resolve := resolverFor(map[string]string{"document:12": "/neu/pfad"})
	editables := []DocumentEditable{
		{Name: "link", Type: "link", Data: json.RawMessage(`"document:12"`)},
		{Name: "gone", Type: "link", Data: json.RawMessage(`"document:77"`)},
		{Name: "text", Type: "wysiwyg", Data: json.RawMessage(`"<a data-ref=\"document:12\" href=\"/neu/pfad\">a</a>"`)},
	}
	out, err := ResolveLinkValues(editables, resolve)
	if err != nil {
		t.Fatal(err)
	}
	if string(out[0].Data) != `"/neu/pfad"` {
		t.Fatalf("resolved link: %s", out[0].Data)
	}
	if string(out[1].Data) != `""` {
		t.Fatalf("unresolved link: %s", out[1].Data)
	}
	if string(out[2].Data) != string(editables[2].Data) {
		t.Fatalf("rich text must stay: %s", out[2].Data)
	}
}
