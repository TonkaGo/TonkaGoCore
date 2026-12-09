package render

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

func TestVideoEditableRendering(t *testing.T) {
	rows := []core.DocumentEditable{{Name: "movie", Type: core.EditableTypeVideo, Data: json.RawMessage(`"{\"asset_id\":\"42\"}"`)}}
	for _, editmode := range []bool{false, true} {
		view := NewDocumentView(context.Background(), rows, nil, nil, nil, editmode, nil)
		out, err := view.Video("movie", Options{"class": `x"y`})
		if err != nil {
			t.Fatal(err)
		}
		html := string(out)
		if !strings.Contains(html, `class="x&#34;y"`) {
			t.Fatalf("class not escaped: %s", html)
		}
		if editmode && !strings.Contains(html, `data-tonkago-type="core/video" data-tonkago-value="42"`) {
			t.Fatalf("missing edit marker: %s", html)
		}
		if !editmode && (!strings.Contains(html, `<video controls preload="metadata" src="/asset/42"`) || strings.Contains(html, "http")) {
			t.Fatalf("missing local video output: %s", html)
		}
	}
	view := NewDocumentView(context.Background(), nil, nil, nil, nil, false, nil)
	out, err := view.Video("empty")
	if err != nil || out != "" {
		t.Fatalf("empty video: %q, %v", out, err)
	}
	if _, err := view.Video("empty", Options{"src": "https://example.test/video.mp4"}); err == nil {
		t.Fatal("unsupported remote source option must fail")
	}
	if _, err := view.Video("empty", Options{"autoplay": true}); err == nil {
		t.Fatal("unsupported options must fail")
	}
}

func TestVideoEditableRenderingRejectsInvalidStoredData(t *testing.T) {
	view := NewDocumentView(context.Background(), []core.DocumentEditable{
		{Name: "movie", Type: core.EditableTypeVideo, Data: json.RawMessage(`{"asset_id":"https://example.test/video.mp4"}`)},
	}, nil, nil, nil, false, nil)
	if _, err := view.Video("movie"); err == nil {
		t.Fatal("invalid stored value must fail")
	}
}
