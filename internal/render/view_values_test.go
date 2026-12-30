package render

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestNumericPrintsZeroAndLargeNumbers(t *testing.T) {
	for stored, want := range map[string]string{"0": "0", "25000000": "25000000", "1234567.5": "1234567.5", "null": ""} {
		rows := editableRows(row("n", "core/numeric", map[string]any{"value": json.RawMessage(stored)}))
		if got := strings.TrimSpace(string(testView(t, rows, false).Editable().Numeric("n"))); got != want {
			t.Errorf("numeric %s = %q, want %q", stored, got, want)
		}
		marker := string(testView(t, rows, true).Editable().Numeric("n"))
		if want != "" && !strings.Contains(marker, `data-tonkago-value="`+want+`"`) {
			t.Errorf("marker of %s = %s", stored, marker)
		}
	}
}

func TestTableRendersRows(t *testing.T) {
	rows := editableRows(row("prices", "core/table", map[string]any{"data": []any{[]any{"Size", "Price"}, []any{"S", "<b>10</b>"}}}))
	got := strings.TrimSpace(string(testView(t, rows, false).Editable().Custom("core/table", "prices")))
	want := `<table class="tonkago-table"><tbody><tr><td>Size</td><td>Price</td></tr><tr><td>S</td><td>&lt;b&gt;10&lt;/b&gt;</td></tr></tbody></table>`
	if got != want {
		t.Errorf("table = %s", got)
	}
	// Studio needs a matrix to start with; visitors see nothing.
	if marker := string(testView(t, nil, true).Editable().Custom("core/table", "new")); !strings.Contains(marker, `data-tonkago-data="{&#34;data&#34;:[]}"`) {
		t.Errorf("new table = %s", marker)
	}
	// Written past the studio: neither a loop over a number nor an error.
	for _, broken := range []any{100000000, "text", []any{"text", 5}} {
		rows := editableRows(row("prices", "core/table", map[string]any{"data": broken}))
		if got := string(testView(t, rows, false).Editable().Custom("core/table", "prices")); strings.Contains(got, "<td>") {
			t.Errorf("broken table %v = %s", broken, got)
		}
	}
}

func TestMultiselectUsesStore(t *testing.T) {
	store := Options{"store": []any{[]any{"a", "Alpha"}, []any{"ab", "Beta <b>"}, []any{"c"}}}
	rows := editableRows(row("topics", "core/multiselect", map[string]any{"values": []any{"ab", "old"}}))
	got := string(testView(t, rows, true).Editable().Multiselect("topics", store))
	for _, want := range []string{
		`<option value="a">Alpha</option>`, `<option value="ab" selected>Beta &lt;b&gt;</option>`,
		`<option value="c">c</option>`, `<option value="old" selected>old</option>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, "eins") {
		t.Errorf("example entries in %s", got)
	}
	if public := strings.TrimSpace(string(testView(t, rows, false).Editable().Multiselect("topics", store))); public != "ab old" {
		t.Errorf("public = %q", public)
	}
}

func TestValueReadsEveryValueType(t *testing.T) {
	editable := testView(t, editableRows(
		row("on", "core/checkbox", map[string]any{"checked": true}),
		row("off", "core/checkbox", map[string]any{"checked": false}),
		row("day", "core/date", map[string]any{"value": "2027-03-15"}),
		row("zero", "core/numeric", map[string]any{"value": 0}),
		row("topics", "core/multiselect", map[string]any{"values": []any{"a", "b"}}),
		row("title", "input", map[string]any{"text": "Hi"}),
		row("rel", "core/relation", map[string]any{"value": map[string]any{"type": "document", "id": 1}}),
		row("rels", "core/relations", map[string]any{"values": []any{map[string]any{"type": "document", "id": 1}}}),
	), false).Editable()
	for name, want := range map[string]any{
		"on": true, "off": false, "day": "2027-03-15", "zero": float64(0),
		"topics": []string{"a", "b"}, "title": "Hi", "rel": nil, "rels": nil, "unset": nil,
	} {
		if got := editable.Value(name); !reflect.DeepEqual(got, want) {
			t.Errorf("Value(%q) = %#v, want %#v", name, got, want)
		}
	}
}
