package render

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

func TestTableEscapingAndData(t *testing.T) {
	data := row("table", tableEditableType, map[string]any{"data": [][]string{{`<script>`, `"'&`}, {"first", "second"}}})
	for _, editmode := range []bool{false, true} {
		view := testView(t, editableRows(data), editmode)
		html, err := view.Table(`"table`, Options{"class": `" onclick="evil`, "width": 700})
		if err != nil {
			t.Fatal(err)
		}
		// Different name does not accidentally expose another editable.
		if strings.Contains(string(html), "script") {
			t.Fatal(html)
		}
		html, err = view.Table("table", Options{"class": `" onclick="evil`, "width": 700})
		if err != nil || strings.Contains(string(html), "<script>") || !strings.Contains(string(html), "&lt;script&gt;") {
			t.Fatalf("unsafe or missing cells: %s (%v)", html, err)
		}
		if editmode && (!strings.Contains(string(html), `data-tonkago-type="core/table"`) || strings.Contains(string(html), `class="tonkago-editable-table " onclick=`)) {
			t.Fatalf("unsafe marker: %s", html)
		}
		rows, err := view.TableData("table")
		if err != nil || rows[1][0] != "first" || rows[1][1] != "second" {
			t.Fatalf("data=%v err=%v", rows, err)
		}
	}
}

func TestTableDefaultsAndCorruptData(t *testing.T) {
	view := testView(t, nil, true)
	options := Options{"defaults": map[string]any{"rows": 2, "cols": 2, "data": [][]string{{"one"}}}}
	html, err := view.Table("a", options)
	if err != nil || strings.Count(string(html), "<td>") != 4 {
		t.Fatalf("defaults: %s %v", html, err)
	}
	options["defaults"] = map[string]any{"rows": 0, "data": [][]string{{"keep me"}}}
	if _, err := view.Table("a", options); err == nil {
		t.Fatal("defaults silently discard data")
	}
	for _, data := range []core.DocumentEditable{
		{Name: "a", Type: "table", Data: json.RawMessage(`{"data":[["plugin"]]}`)},
		{Name: "a", Type: tableEditableType, Data: json.RawMessage(`{"data":[["a"],["b","c"]]}`)},
		{Name: "a", Type: tableEditableType, Data: json.RawMessage(`{"data":[["\ud800"]]}`)},
		{Name: "a", Type: tableEditableType, Data: json.RawMessage(`{"data":[],"extra":1}`)},
	} {
		view = testView(t, editableRows(data), true)
		if _, err := view.Table("a"); err == nil {
			t.Fatalf("accepted invalid stored data: %s", data.Data)
		}
	}
}
