package imaging

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestThumbnailPipelineOrderAndSize(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 100, 50))
	for y := 0; y < 50; y++ {
		for x := 0; x < 100; x++ {
			source.SetNRGBA(x, y, color.NRGBA{R: 200, G: 20, B: 10, A: 255})
		}
	}
	result, err := ApplyThumbnailTransforms(source, []core.ThumbnailTransform{
		{Type: "scale_width", Width: 40},
		{Type: "crop", X: 5, Y: 2, Width: 20, Height: 10},
		{Type: "grayscale"},
	}, 50, 50)
	if err != nil {
		t.Fatal(err)
	}
	if result.Bounds().Dx() != 20 || result.Bounds().Dy() != 10 {
		t.Fatalf("unexpected dimensions: %v", result.Bounds())
	}
	r, g, b, _ := result.At(result.Bounds().Min.X, result.Bounds().Min.Y).RGBA()
	if r != g || g != b {
		t.Fatal("grayscale was not applied")
	}
}

func TestProcessUsesThumbnailPipeline(t *testing.T) {
	source := solid(100, 50, color.RGBA{R: 200, A: 255})
	result, err := Process(source, Operation{
		Format: "png",
		Transformations: []core.ThumbnailTransform{
			{Type: "scale_width", Width: 40},
			{Type: "grayscale"},
		},
		HighResolution: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	decoded, _, err := image.Decode(bytes.NewReader(result))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dx() != 80 || decoded.Bounds().Dy() != 40 {
		t.Fatalf("unexpected dimensions %v", decoded.Bounds())
	}
	r, g, b, _ := decoded.At(10, 10).RGBA()
	if r != g || g != b {
		t.Fatal("grayscale was not applied")
	}
}

func TestThumbnailPipelineRejectsInvalidSteps(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	for _, step := range []core.ThumbnailTransform{
		{Type: "crop", X: 9, Width: 2, Height: 2},
		{Type: "resize", Width: 1_000_000, Height: 1_000_000},
		{Type: "unknown"},
	} {
		if _, err := ApplyThumbnailTransforms(source, []core.ThumbnailTransform{step}, 50, 50); err == nil {
			t.Errorf("accepted invalid step: %+v", step)
		}
	}
}

func TestEmptyPipelineKeepsOriginalSizeAndSupportsDensityAndCropbox(t *testing.T) {
	source := solid(100, 50, color.RGBA{R: 200, A: 255})
	for _, tt := range []struct {
		name         string
		op           Operation
		wantW, wantH int
	}{
		{"original", Operation{PipelineOnly: true, Width: 10, Height: 10, Mode: "focus", Format: "png"}, 100, 50},
		{"density", Operation{PipelineOnly: true, Width: 10, Height: 10, HighResolution: 2, Format: "png"}, 200, 100},
		{"cropbox", Operation{PipelineOnly: true, CropX: 2, CropY: 3, CropW: 20, CropH: 10, Format: "png"}, 20, 10},
		{"legacy", Operation{Width: 10, Height: 10, Mode: "focus", Format: "png"}, 10, 10},
	} {
		t.Run(tt.name, func(t *testing.T) {
			result, err := Process(source, tt.op)
			if err != nil {
				t.Fatal(err)
			}
			decoded, _, err := image.DecodeConfig(bytes.NewReader(result))
			if err != nil || decoded.Width != tt.wantW || decoded.Height != tt.wantH {
				t.Fatalf("dimensions = %dx%d, err = %v; want %dx%d", decoded.Width, decoded.Height, err, tt.wantW, tt.wantH)
			}
		})
	}
}
