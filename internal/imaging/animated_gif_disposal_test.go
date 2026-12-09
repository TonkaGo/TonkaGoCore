package imaging

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
)

func TestAnimatedGIFPartialFramesAndPreviousDisposal(t *testing.T) {
	colors := color.Palette{color.NRGBA{}, color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}}
	first := image.NewPaletted(image.Rect(0, 0, 4, 4), colors)
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			first.SetColorIndex(x, y, 1)
		}
	}
	second := image.NewPaletted(image.Rect(1, 1, 3, 3), colors)
	second.SetColorIndex(1, 1, 2)
	third := image.NewPaletted(image.Rect(0, 0, 1, 1), colors)
	var input bytes.Buffer
	if err := gif.EncodeAll(&input, &gif.GIF{
		Image: []*image.Paletted{first, second, third}, Delay: []int{1, 2, 3},
		Disposal: []byte{gif.DisposalNone, gif.DisposalPrevious, gif.DisposalNone},
		Config:   image.Config{Width: 4, Height: 4, ColorModel: colors},
	}); err != nil {
		t.Fatal(err)
	}
	output, err := Process(input.Bytes(), Operation{Format: "gif", PreserveAnimation: true})
	if err != nil {
		t.Fatal(err)
	}
	result, err := gif.DecodeAll(bytes.NewReader(output))
	if err != nil {
		t.Fatal(err)
	}
	r, _, b, a := result.Image[1].At(1, 1).RGBA()
	if b <= r || a == 0 {
		t.Fatal("partial blue frame was not composited")
	}
	r, _, b, a = result.Image[1].At(2, 2).RGBA()
	if r <= b || a == 0 {
		t.Fatal("transparent pixel failed to retain previous red frame")
	}
	r, _, b, _ = result.Image[2].At(1, 1).RGBA()
	if r <= b {
		t.Fatal("previous disposal did not restore red frame")
	}
}

func TestGIFFrameLimits(t *testing.T) {
	data := []byte{
		'G', 'I', 'F', '8', '9', 'a', 1, 0, 1, 0, 0, 0, 0,
		0x2c, 0, 0, 0, 0, 2, 0, 1, 0, 0, 2, 0, 0x3b,
	}
	if _, err := countGIFFrames(data); err == nil {
		t.Fatal("accepted a frame larger than its logical screen")
	}
}
