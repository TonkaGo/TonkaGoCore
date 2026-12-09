package render

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"reflect"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

func multiselectTestView(data string, editmode bool) *DocumentView {
	var rows []core.DocumentEditable
	if data != "" {
		rows = []core.DocumentEditable{{Name: "categories", Type: multiselectType, Data: json.RawMessage(data)}}
	}
	return NewDocumentView(context.Background(), rows, nil, nil, nil, editmode, nil)
}

func TestMultiselectValues(t *testing.T) {
	for _, tc := range []struct {
		data string
		want []string
	}{
		{"", []string{}},
		{`{"values":[]}`, []string{}},
		{`{"values":["b","a","","b"]}`, []string{"b", "a", "", "b"}},
		{`"{\"values\":[\"b\",\"a\"]}"`, []string{"b", "a"}},
	} {
		view := multiselectTestView(tc.data, false)
		got, err := view.MultiselectValues("categories")
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%s: got %#v, %v; want %#v", tc.data, got, err, tc.want)
		}
		if html, err := view.Multiselect("categories"); html != "" || err != nil {
			t.Fatalf("public html = %q, err = %v", html, err)
		}
	}
}

func TestMultiselectInvalidData(t *testing.T) {
	for _, data := range []string{`null`, `{}`, `{"values":null}`, `{"values":["a",null]}`, `{"values":`, `{"values":2}`} {
		view := multiselectTestView(data, true)
		if _, err := view.Multiselect("categories"); !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("%s: got %v", data, err)
		}
	}
	view := NewDocumentView(context.Background(), []core.DocumentEditable{{Name: "categories", Type: "multiselect", Data: json.RawMessage(`{"values":[]}`)}}, nil, nil, nil, true, nil)
	if _, err := view.MultiselectValues("categories"); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("plugin type accepted: %v", err)
	}
}

func TestMultiselectMarkerAndEscaping(t *testing.T) {
	view := multiselectTestView(`{"values":["b","<removed>","a",""]}`, true)
	got, err := view.Multiselect("categories", Options{
		"store":  [][]string{{"a", `<A>`}, {"b", `B" onclick="alert(1)`}, {"", "Empty"}},
		"width":  200,
		"height": 100,
		"class":  `x" onclick="evil`,
	})
	if err != nil {
		t.Fatal(err)
	}
	html := string(got)
	for _, expected := range []string{
		`data-tonkago-type="core/multiselect"`,
		`data-tonkago-values="[&#34;b&#34;,&#34;\u003cremoved\u003e&#34;,&#34;a&#34;,&#34;&#34;]"`,
		`<option value="a" selected>&lt;A&gt;</option>`,
		`<option value="b" selected>B&#34; onclick=&#34;alert(1)</option>`,
		`<option value="" selected>Empty</option>`,
		`<option value="&lt;removed&gt;" selected>&lt;removed&gt;</option>`,
		`class="x&#34; onclick=&#34;evil"`,
		`style="width:200px;height:100px;"`,
	} {
		if !strings.Contains(html, expected) {
			t.Errorf("missing %q in %s", expected, html)
		}
	}
}

func TestMultiselectInvalidOptions(t *testing.T) {
	view := multiselectTestView(`{"values":[]}`, true)
	for _, options := range []Options{
		{"store": "invalid"}, {"store": [][]string{{"a"}}},
		{"store": [][]string{{"a", "A"}, {"a", "Duplicate"}}},
		{"width": -1}, {"height": 1.5}, {"class": []string{"x"}},
	} {
		if _, err := view.Multiselect("categories", options); !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("%#v: got %v", options, err)
		}
	}

}

func TestMultiselectTemplateValuesEscapeAndErrors(t *testing.T) {
	tpl := template.Must(template.New("test").Parse(`{{range .MultiselectValues "categories"}}<i>{{.}}</i>{{end}}`))
	var out strings.Builder
	if err := tpl.Execute(&out, multiselectTestView(`{"values":["<x>","b"]}`, false)); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != `<i>&lt;x&gt;</i><i>b</i>` {
		t.Fatalf("template output = %q", got)
	}
	out.Reset()
	if err := tpl.Execute(&out, multiselectTestView(`{"values":null}`, false)); err == nil {
		t.Fatal("invalid values must fail template execution")
	}
}
