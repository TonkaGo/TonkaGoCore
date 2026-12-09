package imaging

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
)

func TestAnimatedGIFCanBeRenderedAsStill(t *testing.T) {
	palette := color.Palette{color.Black, color.White}
	first := image.NewPaletted(image.Rect(0, 0, 2, 2), palette)
	second := image.NewPaletted(image.Rect(0, 0, 2, 2), palette)
	second.SetColorIndex(1, 1, 1)
	var input bytes.Buffer
	if err := gif.EncodeAll(&input, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{1, 1}}); err != nil {
		t.Fatal(err)
	}
	output, err := Process(input.Bytes(), Operation{Format: "gif", PreserveAnimation: false})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(output))
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded.Image) != 1 {
		t.Fatalf("still GIF contains %d frames", len(decoded.Image))
	}
}
