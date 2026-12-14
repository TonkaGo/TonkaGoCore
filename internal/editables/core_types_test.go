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
		"core/relation", "core/relations",
	} {
		if _, ok := registry.Type(key); !ok {
			t.Errorf("core type %q not registered", key)
		}
	}

	assets := func(id string) string { return "/assets/" + id }

	filled := registry.RenderWithSources("core/video", map[string]any{"asset_id": "7"}, assets, nil, false)
	if !strings.Contains(filled, "<video") || !strings.Contains(filled, `/assets/7`) {
		t.Errorf("filled video = %q, want video element with asset url", filled)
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
	values := registry.RenderWithSources("core/multiselect", map[string]any{"values": []any{"zwei"}}, assets, nil, true)
	if !strings.Contains(values, "data-tonkago-values=") || !strings.Contains(values, "zwei") || !strings.Contains(values, "selected") {
		t.Errorf("multiselect = %q, want values attribute and selected option", values)
	}
	emptyValues := registry.RenderWithSources("core/multiselect", map[string]any{}, assets, nil, true)
	if !strings.Contains(emptyValues, `data-tonkago-values="[]"`) {
		t.Errorf("empty multiselect = %q, want empty values attribute", emptyValues)
	}
}
