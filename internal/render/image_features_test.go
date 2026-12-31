package render

import (
	"context"
	"encoding/json"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	editablesLoader "github.com/TonkaGo/TonkaGoCore/internal/editables"
	"github.com/TonkaGo/TonkaGoCore/internal/imaging"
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
		`class="tonkago-image-overlay tonkago-image-hotspot" href="/details" aria-label="Mehr erfahren" title="Mehr erfahren"`,
		`left:20%;top:25%;text-decoration:none;color:inherit;z-index:2;width:20%;height:37.5%`,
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
		`class="tonkago-image-placeholder tonkago-media-dropzone"`,
		`min-height:118px`,
		`data-placeholder="image"`,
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

func TestMissingImageAssetBehavesLikeEmpty(t *testing.T) {
	newView := func(editmode bool) *DocumentView {
		view := testView(t, editableRows(row("hero", "image", map[string]any{"asset_id": "9"})), editmode)
		view.SetAssetLookup(func(_ context.Context, id int64) (*core.Asset, error) {
			return nil, core.ErrNotFound
		})
		return view
	}
	// Public: exactly like an empty editable — no error, no hint
	// text, and not even a broken <img> for the gone asset.
	pub, err := newView(false).image("hero")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(pub), "tonkago-missing-asset") || strings.Contains(string(pub), "data-placeholder") {
		t.Fatalf("public missing image must render empty, got %q", pub)
	}
	if strings.Contains(string(pub), "<img") {
		t.Fatalf("public missing image rendered a broken img: %q", pub)
	}
	// Editmode: the usual empty dropzone plus the missing-file hint,
	// and the marker carries no stale asset id, so the existing
	// empty-editable flows (search/upload/drop) refill it directly.
	edit, err := newView(true).image("hero")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`class="tonkago-image-placeholder tonkago-media-dropzone"`,
		`data-missing-asset="9"`,
	} {
		if !strings.Contains(string(edit), want) {
			t.Errorf("editmode missing image missing %q: %s", want, edit)
		}
	}
	if strings.Contains(string(edit), "data-tonkago-value=") {
		t.Fatalf("editmode marker must not carry the gone asset id: %s", edit)
	}
}

func TestCustomDateEditableCarriesValueAttribute(t *testing.T) {
	view := testView(t, editableRows(row("d", "core/date", map[string]any{"value": "2026-01-15"})), true)
	markup := string(view.custom("core/date", "d"))
	if !strings.Contains(markup, `data-tonkago-value="2026-01-15"`) {
		t.Fatalf("date marker missing value attribute: %s", markup)
	}
}

func TestCustomSnippetRenderletCarryIDAttribute(t *testing.T) {
	view := testView(t, editableRows(
		row("s", "core/snippet", map[string]any{"document_id": "42"}),
		row("r", "core/renderlet", map[string]any{"object_id": "7"}),
	), true)
	if markup := string(view.custom("core/snippet", "s")); !strings.Contains(markup, `data-tonkago-value="42"`) {
		t.Fatalf("snippet marker missing document id: %s", markup)
	}
	if markup := string(view.custom("core/renderlet", "r")); !strings.Contains(markup, `data-tonkago-value="7"`) {
		t.Fatalf("renderlet marker missing object id: %s", markup)
	}
}

func TestCoreVideoUsesRenditionsAndPoster(t *testing.T) {
	view := testView(t, editableRows(row("v", "core/video", map[string]any{"asset_id": "16"})), false)
	view.videoThumbSources = func(_ context.Context, id int64, name string) ([]VideoSource, string, error) {
		if name != "poster" {
			t.Fatalf("config = %q, want poster", name)
		}
		return []VideoSource{
			{Media: "(max-width: 600px)", URL: "/video-thumb/small/16", Type: "video/mp4"},
			{Media: "(min-width: 601px)", URL: "/video-thumb/large/16", Type: "video/mp4"},
		}, "/video-thumb/poster/16.jpg", nil
	}
	markup := string(view.custom("core/video", "v"))
	for _, want := range []string{`poster="/video-thumb/poster/16.jpg"`, `media="(max-width: 600px)"`, `/video-thumb/small/16`, `/video-thumb/large/16`} {
		if !strings.Contains(markup, want) {
			t.Fatalf("core/video markup missing %q: %s", want, markup)
		}
	}
	view.videoThumbSources = func(context.Context, int64, string) ([]VideoSource, string, error) {
		return nil, "", nil
	}
	fallback := string(view.custom("core/video", "v"))
	if strings.Contains(fallback, "poster=") || !strings.Contains(fallback, "<video") {
		t.Fatalf("core/video without renditions = %q, want plain video fallback", fallback)
	}
}

// A PDF has no image thumbnail: the field embeds the original file.
func TestCorePDFUsesTheOriginalFile(t *testing.T) {
	view := testView(t, editableRows(row("p", "core/pdf", map[string]any{"asset_id": "25"})), false)
	view.assetFor = func(assetID, thumbnail string) string { return "/" + thumbnail + "/" + assetID }
	if markup := string(view.custom("core/pdf", "p")); !strings.Contains(markup, `data="/`+AssetContentURL+`/25"`) {
		t.Fatalf("core/pdf must embed the original file: %s", markup)
	}
}

func TestCustomVideoRelationSeedEditorAttributes(t *testing.T) {
	view := testView(t, editableRows(
		row("v", "core/video", map[string]any{"asset_id": "9"}),
		row("r", "core/relation", map[string]any{"value": map[string]any{"type": "document", "id": 5}}),
	), true)
	if markup := string(view.custom("core/video", "v")); !strings.Contains(markup, `data-tonkago-value="9"`) {
		t.Fatalf("video marker missing asset id: %s", markup)
	}
	markup := string(view.custom("core/relation", "r"))
	if !strings.Contains(markup, `data-tonkago-data="`) || !strings.Contains(markup, "document") {
		t.Fatalf("relation marker missing data attribute: %s", markup)
	}
}

func TestAreaImageBrickRendersSharedEditableMarkerAndUploadFolder(t *testing.T) {
	registry, err := editablesLoader.LoadAreaBricks(starterBricks(t), nil)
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
	bricks, err := editablesLoader.LoadAreaBricks(dir, nil)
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
	registry, err := editablesLoader.LoadAreaBricks(starterBricks(t), nil)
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
		`class="tonkago-image-placeholder tonkago-media-dropzone"`,
		`min-height:118px`,
		`data-placeholder="image"`,
	} {
		if !strings.Contains(string(output), want) {
			t.Errorf("empty image brick missing %q: %s", want, output)
		}
	}
}

func TestImageEditableServerCropSignsRenditionsAndPlacesOverlaysOnTheFrame(t *testing.T) {
	data, err := json.Marshal(map[string]any{
		"asset_id": "7",
		"crop":     map[string]any{"cropPercent": true, "cropLeft": 10.0, "cropTop": 20.0, "cropWidth": 50.0, "cropHeight": 40.0},
		"hotspots": []any{map[string]any{"left": 20.0, "top": 30.0, "width": 10.0, "height": 15.0, "url": "/details", "title": "Mehr"}},
		"marker":   []any{map[string]any{"left": 80.0, "top": 90.0, "title": "Draussen"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	view := testView(t, []core.DocumentEditable{{Name: "hero", Type: "image", Data: data}}, false)
	width, height := int32(1200), int32(800)
	view.SetAssetLookup(func(context.Context, int64) (*core.Asset, error) {
		return &core.Asset{ID: 7, Type: core.AssetTypeImage, Width: &width, Height: &height}, nil
	})
	var gotRegion *imaging.Region
	view.SetImageRegionSupport(func(_ context.Context, assetID, thumbnail string, region *imaging.Region) (string, imaging.Region, error) {
		gotRegion = region
		return "region=10,20,50,40&rs=abc", imaging.Region{X: 10, Y: 20, W: 50, H: 40}, nil
	})
	output, err := view.image("hero", Options{"thumbnail": "teaser"})
	if err != nil {
		t.Fatal(err)
	}
	got := string(output)
	if gotRegion == nil || gotRegion.X != 10 || gotRegion.W != 50 {
		t.Fatalf("support got region %+v", gotRegion)
	}
	for _, want := range []string{"region=10,20,50,40&amp;rs=abc", `tonkago-image-hotspot`, `left:20%;top:25%`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	for _, unwanted := range []string{"tonkago-image-crop", "aspect-ratio", "Draussen"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("unexpected %q in %s", unwanted, got)
		}
	}
}
