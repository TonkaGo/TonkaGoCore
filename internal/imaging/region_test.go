package imaging

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestProcessRegionPreCropsBeforeTheThumbnail(t *testing.T) {
	source := solid(200, 100, color.RGBA{B: 255, A: 255})
	// The left half (100x100) of the image, then a 50x50 focus thumbnail.
	out, err := Process(source, Operation{
		Region: Region{X: 0, Y: 0, W: 50, H: 100}, Width: 50, Height: 50, Mode: "focus", Format: "png",
	})
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	config, err := png.DecodeConfig(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if config.Width != 50 || config.Height != 50 {
		t.Fatalf("size = %dx%d, want 50x50", config.Width, config.Height)
	}
	if _, err := Process(source, Operation{Region: Region{X: 60, Y: 0, W: 50, H: 100}, Format: "png"}); err == nil {
		t.Fatal("region outside the image accepted")
	}
}

func TestFocusCropRectAndRemapFocus(t *testing.T) {
	x, y, w, h := FocusCropRect(1200, 800, 800, 600, 50, 50)
	if w != 1066 || h != 800 || y != 0 || x != 67 {
		t.Fatalf("focus rect = %d,%d %dx%d", x, y, w, h)
	}
	fx, fy := RemapFocus(30, 40, Region{X: 20, Y: 20, W: 50, H: 50})
	if fx != 20 || fy != 40 {
		t.Fatalf("remapped focus = %g,%g, want 20,40", fx, fy)
	}
	if fx, fy := RemapFocus(0, 0, Region{X: 20, Y: 20, W: 50, H: 50}); fx != 0 || fy != 0 {
		t.Fatalf("unset focus must stay unset, got %g,%g", fx, fy)
	}
}

func TestProcessMirrorsOrientsAndScalesProportionally(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 2))
	img.SetRGBA(0, 0, color.RGBA{R: 255, A: 255}) // red top-left
	var raw bytes.Buffer
	if err := png.Encode(&raw, img); err != nil {
		t.Fatal(err)
	}
	decode := func(out []byte) image.Image {
		decoded, err := png.Decode(bytes.NewReader(out))
		if err != nil {
			t.Fatal(err)
		}
		return decoded
	}
	mirrored, err := Process(raw.Bytes(), Operation{FlipH: true, Format: "png"})
	if err != nil {
		t.Fatal(err)
	}
	if r, _, _, _ := decode(mirrored).At(3, 0).RGBA(); r == 0 {
		t.Fatal("horizontal mirror did not move the red pixel to the right")
	}
	oriented, err := Process(raw.Bytes(), Operation{Orientation: 6, Format: "png"})
	if err != nil {
		t.Fatal(err)
	}
	if bounds := decode(oriented).Bounds(); bounds.Dx() != 2 || bounds.Dy() != 4 {
		t.Fatalf("orientation 6 size = %v", bounds)
	}
	scaled, err := Process(solid(200, 100, color.RGBA{A: 255}), Operation{Width: 50, Format: "png"})
	if err != nil {
		t.Fatal(err)
	}
	if bounds := decode(scaled).Bounds(); bounds.Dx() != 50 || bounds.Dy() != 25 {
		t.Fatalf("proportional scale size = %v", bounds)
	}
}
