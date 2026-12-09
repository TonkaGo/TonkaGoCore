package render

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

func TestPDFEditableRendering(t *testing.T) {
	rows := []core.DocumentEditable{{Name: "file", Type: core.EditableTypePDF, Data: json.RawMessage(`"{\"asset_id\":\"42\"}"`)}}
	for _, editmode := range []bool{false, true} {
		view := NewDocumentView(context.Background(), rows, nil, nil, func(id, _ string) string { return "/thumb/thumb/" + id }, editmode, nil)
		out, err := view.PDF("file", Options{"class": `x"y`})
		if err != nil {
			t.Fatal(err)
		}
		html := string(out)
		if !strings.Contains(html, `class="x&#34;y"`) {
			t.Fatalf("class not escaped: %s", html)
		}
		if editmode && !strings.Contains(html, `data-tonkago-type="core/pdf" data-tonkago-value="42"`) {
			t.Fatalf("missing edit marker: %s", html)
		}
		if !editmode && (!strings.Contains(html, `type="application/pdf"`) || !strings.Contains(html, `data="/asset/42"`)) {
			t.Fatalf("missing PDF output: %s", html)
		}
	}
	view := NewDocumentView(context.Background(), nil, nil, nil, nil, false, nil)
	out, err := view.PDF("empty")
	if err != nil || out != "" {
		t.Fatalf("empty PDF: %q, %v", out, err)
	}
	if _, err := view.PDF("empty", Options{"thumbnail": "unsupported"}); err == nil {
		t.Fatal("unsupported options must fail")
	}
}
