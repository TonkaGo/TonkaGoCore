package editables

import (
	"strings"
	"testing"
)

// The media/element editable types are fixed parts of the core
// (embedded), so they survive volume loss and are available on
// every fresh installation — not just as data-directory copies.
func TestEmbeddedCoreTypesRegistered(t *testing.T) {
	registry, err := LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"image", "input", "link", "textarea", "wysiwyg",
		"core/video", "core/pdf", "core/snippet", "core/renderlet",
		"core/checkbox", "core/date", "core/numeric", "core/multiselect",
		"core/relation", "core/relations", "core/table", "core/block", "core/embed",
	} {
		if _, ok := registry.Type(key); !ok {
			t.Errorf("core type %q not registered", key)
		}
	}

	assets := func(id string) string { return "/assets/" + id }

	filled := registry.RenderWithSources("core/video", map[string]any{"asset_id": "7"}, assets, nil, false)
	// The fallback source is the asset URL of the caller (the original file).
	if !strings.Contains(filled, "<video") || !strings.Contains(filled, `<source src="/assets/7">`) {
		t.Errorf("filled video = %q, want video element with the original file", filled)
	}
	// Empty editmode renders no server markup at all: the studio
	// editor builds the dropzones itself (attachVideoEditable etc.).
	emptyEdit := registry.RenderWithSources("core/video", map[string]any{}, assets, nil, true)
	if strings.Contains(emptyEdit, "<video") || strings.Contains(emptyEdit, "dropzone") {
		t.Errorf("empty editmode video must render nothing server-side, got %q", emptyEdit)
	}
	emptyPublic := registry.RenderWithSources("core/video", map[string]any{}, assets, nil, false)
	if strings.Contains(emptyPublic, "Video hier ablegen") || strings.Contains(emptyPublic, "<video") {
		t.Errorf("empty public video must render nothing, got %q", emptyPublic)
	}

	for _, key := range []string{"core/pdf", "core/snippet", "core/renderlet"} {
		out := registry.RenderWithSources(key, map[string]any{}, assets, nil, true)
		if strings.Contains(out, "dropzone") {
			t.Errorf("%s empty editmode must not carry dropzone markup (studio owns it): %q", key, out)
		}
	}

	checked := registry.RenderWithSources("core/checkbox", map[string]any{"checked": true}, assets, nil, false)
	if !strings.Contains(checked, "checked") {
		t.Errorf("checkbox = %q, want checked attribute", checked)
	}

	// The multiselect widget reads its initial values from the
	// data-tonkago-values JSON attribute on the select element.
	values := registry.RenderWithSources("core/multiselect", map[string]any{
		"values":  []any{"zwei"},
		"choices": []any{map[string]any{"Value": "zwei", "Label": "Zwei", "Selected": true}},
	}, assets, nil, true)
	if !strings.Contains(values, "data-tonkago-values=") || !strings.Contains(values, "zwei") || !strings.Contains(values, "selected") {
		t.Errorf("multiselect = %q, want values attribute and selected option", values)
	}
	emptyValues := registry.RenderWithSources("core/multiselect", map[string]any{}, assets, nil, true)
	if !strings.Contains(emptyValues, `data-tonkago-values="[]"`) {
		t.Errorf("empty multiselect = %q, want empty values attribute", emptyValues)
	}

	// Public shapes follow the original demo types recovered from the
	// Copilot session: numeric/date render as text (snippet/renderlet
	// resolve through the view's snippet resolver and degrade to
	// nothing without one), multiselect as text outside editmode and
	// as select inside it.
	if out := registry.RenderWithSources("core/numeric", map[string]any{"value": float64(42)}, assets, nil, false); strings.TrimSpace(out) != "42" {
		t.Errorf("numeric public = %q, want %q", out, "42")
	}
	if out := registry.RenderWithSources("core/date", map[string]any{"value": "2026-01-15"}, assets, nil, false); strings.TrimSpace(out) != "2026-01-15" {
		t.Errorf("date public = %q, want date text", out)
	}
	if out := registry.RenderWithSources("core/snippet", map[string]any{"document_id": "42"}, assets, nil, false); strings.TrimSpace(out) != "" {
		t.Errorf("snippet public = %q, want empty", out)
	}
	if out := registry.RenderWithSources("core/renderlet", map[string]any{"document_id": "7"}, assets, nil, false); strings.TrimSpace(out) != "" {
		t.Errorf("renderlet public = %q, want empty", out)
	}
	multiPublic := registry.RenderWithSources("core/multiselect", map[string]any{"values": []any{"zwei"}}, assets, nil, false)
	if strings.Contains(multiPublic, "<select") || !strings.Contains(multiPublic, "zwei") {
		t.Errorf("multiselect public = %q, want value text without select", multiPublic)
	}
	// Public checkbox is disabled; editmode checkbox is not.
	if out := registry.RenderWithSources("core/checkbox", map[string]any{"checked": true}, assets, nil, false); !strings.Contains(out, "disabled") {
		t.Errorf("checkbox public = %q, want disabled input", out)
	}
	if out := registry.RenderWithSources("core/checkbox", map[string]any{"checked": true}, assets, nil, true); strings.Contains(out, "disabled") {
		t.Errorf("checkbox editmode = %q, want enabled input", out)
	}

	if out := registry.RenderWithSources("core/embed", map[string]any{"url": "https://www.youtube.com/watch?v=dQw4w9WgXcQ"}, assets, nil, false); !strings.Contains(out, "youtube-nocookie.com/embed/dQw4w9WgXcQ") {
		t.Errorf("embed youtube = %q, want nocookie iframe", out)
	}
	if out := registry.RenderWithSources("core/embed", map[string]any{"url": "https://vimeo.com/123456789"}, assets, nil, false); !strings.Contains(out, "player.vimeo.com/video/123456789") {
		t.Errorf("embed vimeo = %q, want vimeo iframe", out)
	}
	if out := registry.RenderWithSources("core/embed", map[string]any{"url": "https://www.dailymotion.com/video/x8abc12"}, assets, nil, false); !strings.Contains(out, "dailymotion.com/embed/video/x8abc12") {
		t.Errorf("embed dailymotion = %q, want dailymotion iframe", out)
	}
	if out := registry.RenderWithSources("core/embed", map[string]any{"url": "https://example.com/video"}, assets, nil, false); strings.Contains(out, "<iframe") {
		t.Errorf("embed unknown = %q, want empty", out)
	}
}
