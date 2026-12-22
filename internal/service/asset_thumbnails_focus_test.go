package service

import (
	"encoding/json"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestFocusFromMetadata(t *testing.T) {
	for _, tt := range []struct {
		input string
		x, y  float64
	}{
		{input: `{}`, x: 0, y: 0},
		{input: `{"description":"test"}`, x: 0, y: 0},
		{input: `{"focus_x":0,"focus_y":0}`, x: 0, y: 0},
		{input: `{"focus_x":25}`, x: 25, y: 50},
	} {
		x, y := focusFromMetadata(json.RawMessage(tt.input))
		if x != tt.x || y != tt.y {
			t.Errorf("%s: got %g,%g; want %g,%g", tt.input, x, y, tt.x, tt.y)
		}
	}
}

func TestPipelineOnlyVariantsInheritTransformationsWithoutHiddenScaling(t *testing.T) {
	pipelineOnly := true
	config := core.ThumbnailConfig{
		Width: 800, Height: 600, PipelineOnly: &pipelineOnly,
		Transformations: []core.ThumbnailTransform{{Type: "resize", Width: 600, Height: 400}},
		Responsive:      []core.ThumbnailResponsiveVariant{{Width: 400, Height: 300}},
	}
	variant, err := thumbnailVariantConfig(config, 0)
	if err != nil || variant.Transformations[0].Width != 600 || variant.Transformations[0].Height != 400 {
		t.Fatalf("pipeline variant = %+v, %v", variant, err)
	}
	pipelineOnly = false
	variant, err = thumbnailVariantConfig(config, 0)
	if err != nil || variant.Transformations[0].Width != 300 || variant.Transformations[0].Height != 200 {
		t.Fatalf("legacy variant = %+v, %v", variant, err)
	}
}

func TestCropboxFromMetadata(t *testing.T) {
	box, err := cropboxFromMetadata(json.RawMessage(`{"crop_box":{"x":2,"y":3,"width":20,"height":10}}`))
	if err != nil || box.CropX != 2 || box.CropY != 3 || box.CropW != 20 || box.CropH != 10 {
		t.Fatalf("crop box = %+v, %v", box, err)
	}
	if _, err := cropboxFromMetadata(json.RawMessage(`{"crop_box":{"x":8190,"y":0,"width":4,"height":4}}`)); err == nil {
		t.Fatal("accepted out-of-bounds crop box")
	}
}

func TestThumbnailMetadataStateTracksOnlyFocusAndCropBox(t *testing.T) {
	base := thumbnailMetadataState(json.RawMessage(`{"title":"A","focus_x":30,"focus_y":40}`))
	if base == "" {
		t.Fatal("focus point must be part of the state")
	}
	if got := thumbnailMetadataState(json.RawMessage(`{"title":"B","alt":{"de":"x"},"custom":[{"name":"n"}],"focus_x":30,"focus_y":40}`)); got != base {
		t.Fatalf("title/alt/custom must not change the state: %q != %q", got, base)
	}
	if got := thumbnailMetadataState(json.RawMessage(`{"title":"A","focus_x":31,"focus_y":40}`)); got == base {
		t.Fatal("a moved focus point must change the state")
	}
	if got := thumbnailMetadataState(json.RawMessage(`{"title":"A"}`)); got != "" {
		t.Fatalf("no focus/crop box means an empty state, got %q", got)
	}
	if got := thumbnailMetadataState(json.RawMessage(`{"crop_box":{"x":1,"y":2,"width":3,"height":4}}`)); got == "" {
		t.Fatal("crop box must be part of the state")
	}
}
