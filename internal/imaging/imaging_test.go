package imaging

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func solid(w, h int, c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		panic(err)
	}
	return out.Bytes()
}

func TestProcessScalesPNG(t *testing.T) {
	source := solid(100, 100, color.RGBA{R: 255, A: 255})
	out, err := Process(source, Operation{Width: 50, Height: 50, Format: "png"})
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	config, err := png.DecodeConfig(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if config.Width != 50 || config.Height != 50 {
		t.Fatalf("size = %dx%d, want 50x50", config.Width, config.Height)
	}
}

func TestThumbnailModes(t *testing.T) {
	source := solid(200, 100, color.RGBA{R: 255, A: 255})
	for _, tt := range []struct {
		mode          string
		width, height int
	}{
		{mode: "focus", width: 100, height: 100},
		{mode: "fit", width: 100, height: 50},
		{mode: "stretch", width: 100, height: 100},
	} {
		t.Run(tt.mode, func(t *testing.T) {
			out, err := Process(source, Operation{
				Width: 100, Height: 100, Mode: tt.mode, FocusX: 50, FocusY: 50, Format: "png",
			})
			if err != nil {
				t.Fatal(err)
			}
			width, height, err := DecodeDimensions(out)
			if err != nil || width != tt.width || height != tt.height {
				t.Fatalf("dimensions = %dx%d, err = %v; want %dx%d", width, height, err, tt.width, tt.height)
			}
		})
	}
}

func TestProcessCropsAroundFocus(t *testing.T) {
	// 200x100 source: left half red, right half blue. A focus crop to
	// 100x100 with focus on the right must contain blue.
	source := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			if x < 100 {
				source.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
			} else {
				source.SetRGBA(x, y, color.RGBA{B: 255, A: 255})
			}
		}
	}
	var raw bytes.Buffer
	if err := png.Encode(&raw, source); err != nil {
		t.Fatal(err)
	}

	out, err := Process(raw.Bytes(), Operation{
		Width: 100, Height: 100, FocusX: 100, FocusY: 50, Format: "png",
	})
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode result: %v", err)
	}
	// Center pixel of the 100x100 crop must be blue (right half).
	center, ok := decoded.At(50, 50).(color.RGBA)
	if !ok || center.B == 0 || center.R != 0 {
		t.Fatalf("center pixel = %+v, want blue", decoded.At(50, 50))
	}
	out, err = Process(raw.Bytes(), Operation{Mode: "focus", Width: 100, Height: 100, Format: "png"})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err = png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	red, _, blue, _ := decoded.At(50, 50).RGBA()
	if red == 0 || blue != 0 {
		t.Fatal("focus at origin did not select the left side")
	}
}

func TestProcessExplicitCrop(t *testing.T) {
	source := solid(100, 100, color.RGBA{G: 255, A: 255})
	out, err := Process(source, Operation{CropX: 10, CropY: 10, CropW: 40, CropH: 40, Format: "png"})
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	config, err := png.DecodeConfig(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if config.Width != 40 || config.Height != 40 {
		t.Fatalf("size = %dx%d, want 40x40", config.Width, config.Height)
	}
}

func TestProcessJPEGQuality(t *testing.T) {
	source := solid(50, 50, color.RGBA{A: 255})
	out, err := Process(source, Operation{Width: 25, Height: 25, Format: "jpeg", Quality: 90})
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if len(out) == 0 {
		t.Fatal("jpeg output empty")
	}
}

func TestDecodeDimensions(t *testing.T) {
	width, height, err := DecodeDimensions(solid(120, 60, color.RGBA{A: 255}))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if width != 120 || height != 60 {
		t.Fatalf("dimensions = %dx%d, want 120x60", width, height)
	}
}

func TestSupportedRejectsNonImages(t *testing.T) {
	if Supported([]byte("not an image")) {
		t.Fatal("plain bytes must not decode")
	}
}
