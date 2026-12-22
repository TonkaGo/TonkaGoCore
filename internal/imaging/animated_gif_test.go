package imaging

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestAnimatedGIFPipelinePreservesFramesAndTiming(t *testing.T) {
	colors := color.Palette{color.NRGBA{}, color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}}
	first := image.NewPaletted(image.Rect(0, 0, 8, 8), colors)
	second := image.NewPaletted(image.Rect(0, 0, 8, 8), colors)
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			first.SetColorIndex(x, y, 1)
			second.SetColorIndex(x, y, 2)
		}

	}
	var input bytes.Buffer
	if err := gif.EncodeAll(&input, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{7, 11}, LoopCount: 3}); err != nil {
		t.Fatal(err)
	}
	output, err := Process(input.Bytes(), Operation{
		Format:            "gif",
		Transformations:   []core.ThumbnailTransform{{Type: "scale_width", Width: 4}},
		PreserveAnimation: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(output))
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded.Image) != 2 || decoded.Delay[0] != 7 || decoded.Delay[1] != 11 || decoded.LoopCount != 3 {
		t.Fatalf("animation was not preserved: %+v", decoded)
	}
	if decoded.Config.Width != 4 || decoded.Config.Height != 4 {
		t.Fatalf("unexpected dimensions %dx%d", decoded.Config.Width, decoded.Config.Height)
	}
	r0, _, b0, _ := decoded.Image[0].At(2, 2).RGBA()
	r1, _, b1, _ := decoded.Image[1].At(2, 2).RGBA()
	if r0 <= b0 || b1 <= r1 {
		t.Fatal("frame colors were not preserved")
	}
}
