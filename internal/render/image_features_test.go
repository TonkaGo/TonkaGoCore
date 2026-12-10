package render

import (
	"context"
	"encoding/json"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	editablesLoader "github.com/tonkago/tonkago/internal/editables"
)

func TestDecorateImageMarkupRendersCropAndSafeClickableHotspots(t *testing.T) {
	view := testView(t, nil, false)
	width, height := int32(1200), int32(800)
	view.SetAssetLookup(func(context.Context, int64) (*core.Asset, error) {
		return &core.Asset{Width: &width, Height: &height}, nil
	})
	markup, err := view.decorateImageMarkup(template.HTML(`<img src="/asset/7" style="max-width:100%">`), "7", map[string]any{
		"crop": map[string]any{
			"cropPercent": true,
			"cropLeft":    10.0, "cropTop": 20.0, "cropWidth": 50.0, "cropHeight": 40.0,
		},
		"hotspots": []any{
			map[string]any{
				"left": 20.0, "top": 30.0, "width": 10.0, "height": 15.0,
				"name": "Details", "title": "Mehr erfahren", "url": "/details",
			},
		},
		"marker": []any{
			map[string]any{"left": 25.0, "top": 35.0, "title": "Punkt"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := string(markup)
	for _, want := range []string{
		`class="tonkago-image-stage"`,
		`aspect-ratio:1.875`,
		`class="tonkago-image-overlay" href="/details" aria-label="Mehr erfahren" title="Mehr erfahren"`,
		`left:20%;top:25%;text-decoration:none;color:inherit;width:20%;height:37.5%`,
		`title="Punkt"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("rendered image missing %q: %s", want, got)
		}
	}
}

func TestDecorateImageMarkupRejectsInvalidCropAndRequiresDimensions(t *testing.T) {
	view := testView(t, nil, false)
	_, err := view.decorateImageMarkup(template.HTML(`<img src="/asset/7">`), "7", map[string]any{
		"crop": map[string]any{
			"cropPercent": true,
			"cropLeft":    90.0, "cropTop": 0.0, "cropWidth": 20.0, "cropHeight": 50.0,
		},
	})
	if err == nil {
		t.Fatal("out-of-bounds crop accepted")
	}

	view.SetAssetLookup(func(context.Context, int64) (*core.Asset, error) {
		return &core.Asset{}, nil
	})
	_, err = view.decorateImageMarkup(template.HTML(`<img src="/asset/7">`), "7", map[string]any{
		"crop": map[string]any{
			"cropPercent": true,
			"cropLeft":    0.0, "cropTop": 0.0, "cropWidth": 50.0, "cropHeight": 50.0,
		},
	})
	if err == nil {
		t.Fatal("crop without asset dimensions accepted")
	}

	_, err = view.decorateImageMarkup(template.HTML(`<img src="/asset/7">`), "7", map[string]any{
		"hotspots": []any{
			map[string]any{"left": 0.0, "top": 0.0, "width": 10.0, "height": 10.0, "url": "javascript:alert(1)"},
		},
	})
	if err == nil {
		t.Fatal("unsafe hotspot URL accepted")
	}
}

func TestImageEditableExposesUploadDestinationHints(t *testing.T) {
	view := testView(t, nil, true)
	markup, err := view.image("hero", Options{
		"uploadFolderID": int64(12),
		"uploadPath":     "media/uploads",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`data-tonkago-upload-folder-id="12"`,
		`data-tonkago-upload-path="media/uploads"`,
	} {
		if !strings.Contains(string(markup), want) {
			t.Errorf("image marker missing %q: %s", want, markup)
		}
	}
}

func TestEmptyImageEditableRendersDropPlaceholderInEditmode(t *testing.T) {
	view := testView(t, nil, true)
	markup, err := view.image("hero")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`class="tonkago-image-placeholder"`,
		`width:240px;min-width:min(240px,100%);min-height:160px`,
		"Bild hier ablegen oder über das Menü auswählen",
	} {
		if !strings.Contains(string(markup), want) {
			t.Errorf("empty image editable missing %q: %s", want, markup)
		}
	}
	publicView := testView(t, nil, false)
	publicMarkup, err := publicView.image("hero")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(publicMarkup), "tonkago-image-placeholder") {
		t.Fatalf("public empty image rendered an editmode placeholder: %s", publicMarkup)
	}
}

func TestAreaImageBrickRendersSharedEditableMarkerAndUploadFolder(t *testing.T) {
	registry, err := editablesLoader.LoadAreaBricks("../../bricks")
	if err != nil {
		t.Fatal(err)
	}
	types, err := editablesLoader.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{"bricks": []any{
		map[string]any{"type": "image", "data": map[string]any{
			"asset_id": "7", "thumbnail": "hero", "upload_folder_id": "12",
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	view := NewDocumentView(context.Background(), []core.DocumentEditable{{
		Name: "areas:content", Type: "block", Data: data,
	}}, registry, types, func(id, preset string) string {
		return "/thumb/" + preset + "/" + id
	}, true, nil)
	view.SetAssetLookup(func(context.Context, int64) (*core.Asset, error) {
		return &core.Asset{}, nil
	})
	output, err := view.area("content")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`data-tonkago-editable="asset_id"`,
		`data-tonkago-type="image"`,
		`data-tonkago-upload-folder-id="12"`,
		`data-tonkago-thumbnail="hero"`,
	} {
		if !strings.Contains(string(output), want) {
			t.Errorf("brick marker missing %q: %s", want, output)
		}
	}
}

func TestBrickImageUsesExplicitTemplateOptions(t *testing.T) {
	dir := t.TempDir()
	for _, spec := range []struct {
		key, view string
	}{
		{"configured", `{{ .Doc.Editable.Image "photo" (dict "uploadFolderID" .upload_folder_id) }}`},
		{"unconfigured", `{{ .Doc.Editable.Image "photo" }}`},
	} {
		folder := filepath.Join(dir, spec.key)
		if err := os.Mkdir(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		manifest := `{"fields":[{"name":"photo","type":"asset"}],"settings":[{"name":"upload_folder_id","type":"asset_folder"}]}`
		if err := os.WriteFile(filepath.Join(folder, "brick.json"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, "render.html"), []byte(spec.view), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bricks, err := editablesLoader.LoadAreaBricks(dir)
	if err != nil {
		t.Fatal(err)
	}
	types, err := editablesLoader.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"configured", "unconfigured"} {
		t.Run(key, func(t *testing.T) {
			view := NewDocumentView(context.Background(), editableRows(row("areas:content", "block", map[string]any{
				"bricks": []any{map[string]any{"type": key, "data": map[string]any{
					"photo": "7", "upload_folder_id": "12",
				}}},
			})), bricks, types, func(id, _ string) string { return "/asset/" + id }, true, nil)
			output, err := view.area("content")
			if err != nil {
				t.Fatal(err)
			}
			got := string(output)
			if !strings.Contains(got, `data-tonkago-editable="photo"`) || !strings.Contains(got, `data-tonkago-value="7"`) {
				t.Fatalf("brick image field missing: %s", got)
			}
			if hasFolder := strings.Contains(got, `data-tonkago-upload-folder-id="12"`); hasFolder != (key == "configured") {
				t.Fatalf("unexpected explicit upload option: %s", got)
			}
		})
	}
}

func TestEmptyImageBrickRendersDropPlaceholderInEditmode(t *testing.T) {
	registry, err := editablesLoader.LoadAreaBricks("../../bricks")
	if err != nil {
		t.Fatal(err)
	}
	types, err := editablesLoader.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{"bricks": []any{
		map[string]any{"type": "image", "data": map[string]any{}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	view := NewDocumentView(context.Background(), []core.DocumentEditable{{
		Name: "areas:content", Type: "block", Data: data,
	}}, registry, types, nil, true, nil)
	output, err := view.area("content")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`class="tonkago-image-placeholder"`,
		`width:240px;min-width:min(240px,100%);min-height:160px`,
		"Bild hier ablegen oder über das Menü auswählen",
	} {
		if !strings.Contains(string(output), want) {
			t.Errorf("empty image brick missing %q: %s", want, output)
		}
	}
}
