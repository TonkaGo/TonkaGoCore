package imaging

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestWatermarkOutput(t *testing.T) {
	var src bytes.Buffer
	if err := png.Encode(&src, image.NewRGBA(image.Rect(0, 0, 400, 200))); err != nil {
		t.Fatal(err)
	}
	process := func(mark core.ThumbnailTransform, logo image.Image) image.Image {
		t.Helper()
		data, err := Process(src.Bytes(), Operation{Format: "png", HighResolution: 2, WatermarkImage: logo, Transformations: []core.ThumbnailTransform{{Type: "resize", Width: 120, Height: 80}, mark}})
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Size() != image.Pt(240, 160) {
			t.Fatal(img.Bounds())
		}
		return img
	}
	mark := core.ThumbnailTransform{Type: "watermark", Position: "bottom-right", Size: 12, Margin: 5, Opacity: 50, Text: "© René", Shadow: true}
	img := process(mark, nil)
	count := 0
	for y := range 160 {
		for x := range 240 {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
				count++
				if x >= 230 || y >= 150 || y < 110 || x < 100 {
					t.Fatalf("outside margin at %d,%d", x, y)
				}
			}
		}
	}
	if count < 100 {
		t.Fatal("no text output")
	}
	logo := image.NewNRGBA(image.Rect(0, 0, 8, 4))
	logo.Set(1, 1, color.NRGBA{R: 255, A: 128})
	mark.AssetID, mark.Text, mark.Shadow = 5, "", false
	for position, point := range map[string]image.Point{"top-left": {11, 11}, "top-right": {223, 11}, "bottom-left": {11, 147}, "bottom-right": {223, 147}, "center": {117, 79}} {
		mark.Position = position
		out := process(mark, logo)
		if r, _, _, a := out.At(point.X, point.Y).RGBA(); a>>8 != 64 || r != a {
			t.Errorf("%s: %v", position, out.At(point.X, point.Y))
		}
		if _, _, _, a := out.At(point.X-1, point.Y).RGBA(); a != 0 {
			t.Error("transparent background lost")
		}
	}
}
