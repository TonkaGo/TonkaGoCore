package render

import (
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

func TestNumericDefaultOnlyForMissingRow(t *testing.T) {
	view := &DocumentView{editables: map[string]core.DocumentEditable{}}
	options := Options{"defaultValue": "7"}
	for _, tt := range []struct {
		data, want string
	}{
		{"", "7"},
		{`{"value":0}`, "0"},
		{`"{\"value\":0}"`, "0"},
		{`{"value":null}`, ""},
		{`{"value":-1.5}`, "-1.5"},
	} {
		if tt.data != "" {
			view.editables["x"] = core.DocumentEditable{Type: numericEditableKind, Data: []byte(tt.data)}
		} else {
			delete(view.editables, "x")
		}
		got, err := view.Numeric("x", options)
		if err != nil || string(got) != tt.want {
			t.Fatalf("data %s: got %q, %v; want %q", tt.data, got, err, tt.want)
		}
	}
}

func TestNumericEditMarkerAndOptions(t *testing.T) {
	view := &DocumentView{editmode: true, editables: map[string]core.DocumentEditable{
		`x" onclick="bad`: {Type: numericEditableKind, Data: []byte(`{"value":0}`)},
	}}
	got, err := view.Numeric(`x" onclick="bad`, Options{"minValue": 0, "maxValue": 10, "decimalPrecision": 2, "width": 120, "class": `" onmouseover="bad`, "required": true})
	if err != nil {
		t.Fatal(err)
	}
	html := string(got)
	for _, part := range []string{`data-tonkago-type="core/numeric"`, `data-tonkago-value="0"`, `data-tonkago-min="0"`, `data-tonkago-max="10"`, `data-tonkago-precision="2"`, `data-tonkago-required="true"`, `&#34;`} {
		if !strings.Contains(html, part) {
			t.Fatalf("missing %q in %s", part, html)
		}
	}
	for _, opts := range []Options{{"minValue": 5, "maxValue": 1}, {"width": -1}, {"decimalPrecision": 1.5}, {"reload": true}, {"defaultValue": "NaN"}} {
		if _, err := view.Numeric("x", opts); err == nil {
			t.Fatalf("expected invalid options error: %#v", opts)
		}
	}
}

func TestDateRenderAndOptions(t *testing.T) {
	view := &DocumentView{editables: map[string]core.DocumentEditable{
		"date":  {Type: dateEditableKind, Data: []byte(`{"value":"2024-02-29"}`)},
		"empty": {Type: dateEditableKind, Data: []byte(`{"value":null}`)},
	}}
	got, err := view.Date("date", Options{"outputIsoFormat": "DD.MM.YYYY"})
	if err != nil || got != "29.02.2024" {
		t.Fatalf("got %q, %v", got, err)
	}
	view.editables["date"] = core.DocumentEditable{Type: dateEditableKind, Data: []byte(`"{\"value\":\"2024-02-29\"}"`)}
	got, err = view.Date("date", Options{"outputIsoFormat": "DD.MM.YYYY"})
	if err != nil || got != "29.02.2024" {
		t.Fatalf("double-encoded date got %q, %v", got, err)
	}
	got, err = view.Date("empty")
	if err != nil || got != "" {
		t.Fatalf("empty got %q, %v", got, err)
	}
	view.editmode = true
	got, err = view.Date("date")
	if err != nil || !strings.Contains(string(got), `data-tonkago-value="2024-02-29"`) {
		t.Fatalf("marker got %q, %v", got, err)
	}
	if _, err := view.Date("date", Options{"format": []string{"bad"}}); err == nil {
		t.Fatal("expected invalid format error")
	}
	view.editables["date"] = core.DocumentEditable{Type: dateEditableKind, Data: []byte(`{"value":"2023-02-29"}`)}
	if _, err := view.Date("date"); err == nil {
		t.Fatal("expected invalid date error")
	}
}
