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
		// gallery asset_ids are indexed too (image/gallery/video editables)
		{FieldName: "gallery", TargetType: "asset", TargetID: 4},
		{FieldName: "gallery", TargetType: "asset", TargetID: 5},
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

func TestNormalizeRewritesAnchorsInsideEncodedBrickPayloads(t *testing.T) {
	resolve := resolverFor(map[string]string{"document:6": "/ziel"})
	inner := `{"text":"<p><a href=\"/_tonkago/document/6\">x</a></p>"}`
	outer, _ := json.Marshal(inner)
	out, changed, err := NormalizeEditables([]DocumentEditable{{Name: "areas:content", Type: "block", Data: outer}}, resolve)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected the nested anchor to be rewritten")
	}
	var decoded string
	if err := json.Unmarshal(out[0].Data, &decoded); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(decoded, `data-ref=\"document:6\"`) || !strings.Contains(decoded, `href=\"/ziel\"`) {
		t.Fatalf("nested anchor not normalized: %s", decoded)
	}
}

func TestExtractContentReferencesIncludesImageAssets(t *testing.T) {
	refs := ExtractContentReferences([]DocumentEditable{
		{Name: "demo_image", Type: "image", Data: json.RawMessage(`{"asset_id":3}`)},
		{Name: "gallery", Type: "gallery", Data: json.RawMessage(`{"asset_ids":[4,5]}`)},
	})
	want := map[int64]bool{3: true, 4: true, 5: true}
	for _, ref := range refs {
		if ref.TargetType == RefAsset {
			delete(want, ref.TargetID)
		}
	}
	if len(want) != 0 {
		t.Fatalf("asset references missing: %v (got %+v)", want, refs)
	}
}

func TestAssetIDsFromDoublyEncodedBrickPayload(t *testing.T) {
	inner := `{"bricks":[{"type":"image","data":{"asset_id":2}},{"type":"video","data":{"asset_id":7}}]}`
	outer, _ := json.Marshal(inner)
	ids := EditableAssetIDs([]DocumentEditable{{Name: "areas:content", Type: "block", Data: outer}})
	if len(ids) != 2 || ids[0] != 2 || ids[1] != 7 {
		t.Fatalf("asset ids = %v, want [2 7]", ids)
	}
	refs := ExtractContentReferences([]DocumentEditable{{Name: "areas:content", Type: "block", Data: outer}})
	found := 0
	for _, ref := range refs {
		if ref.TargetType == RefAsset {
			found++
		}
	}
	if found != 2 {
		t.Fatalf("asset references indexed = %d, want 2 (%+v)", found, refs)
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
