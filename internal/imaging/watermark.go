package imaging

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"sync"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

var watermarkFont = sync.OnceValues(func() (*opentype.Font, error) {
	return opentype.Parse(goregular.TTF)
})

// DecodeWatermark bounds logo memory independently of the photo dimensions.
func DecodeWatermark(data []byte) (image.Image, error) {
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (kind != "png" && kind != "jpeg" && kind != "webp") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 {
		return nil, fmt.Errorf("invalid watermark image")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

func textMark(text string, size int, shadow bool) (image.Image, error) {
	f, err := watermarkFont()
	if err != nil {
		return nil, err
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil, err
	}
	defer func() { _ = face.Close() }()
	bounds, _ := font.BoundString(face, text)
	w, h := bounds.Max.X.Ceil()-bounds.Min.X.Floor(), bounds.Max.Y.Ceil()-bounds.Min.Y.Floor()
	if w < 1 || h < 1 || w*h > 8<<20 {
		return nil, fmt.Errorf("invalid watermark text bounds")
	}
	img := image.NewRGBA(image.Rect(0, 0, w+1, h+1))
	start := fixed.P(-bounds.Min.X.Floor(), -bounds.Min.Y.Floor())
	d := font.Drawer{Dst: img, Face: face, Src: image.White, Dot: start}
	if shadow {
		shade := font.Drawer{Dst: img, Face: face, Src: image.NewUniform(color.NRGBA{A: 170}), Dot: start.Add(fixed.P(1, 1))}
		shade.DrawString(text)
	}
	d.DrawString(text)
	return img, nil
}

// Apply at output resolution, preserving the aspect ratio even on small variants.
func applyWatermark(src image.Image, step core.ThumbnailTransform, logo image.Image, density float64) (image.Image, error) {
	if density <= 0 {
		density = 1
	}
	size := max(1, int(math.Round(float64(step.Size)*density)))
	b := src.Bounds()
	margin := min(int(math.Round(float64(step.Margin)*density)), min(b.Dx(), b.Dy())/4)
	if step.AssetID == 0 {
		var err error
		logo, err = textMark(step.Text, min(size, 512), step.Shadow)
		if err != nil {
			return nil, err
		}
	} else if logo == nil {
		return nil, fmt.Errorf("missing watermark image")
	}
	width, height := logo.Bounds().Dx(), logo.Bounds().Dy()
	maxW := b.Dx() - 2*margin
	if step.AssetID != 0 {
		maxW = min(size, maxW)
	}
	factor := min(1.0, float64(maxW)/float64(width), float64(b.Dy()-2*margin)/float64(height))
	if factor < 1 {
		width = max(1, int(math.Round(float64(width)*factor)))
		height = max(1, int(math.Round(float64(height)*factor)))
		logo = scaleImage(logo, width, height)
	}
	x, y := b.Max.X-margin-width, b.Max.Y-margin-height
	switch step.Position {
	case "top-left":
		x, y = b.Min.X+margin, b.Min.Y+margin
	case "top-right":
		y = b.Min.Y + margin
	case "bottom-left":
		x = b.Min.X + margin
	case "center":
		x, y = b.Min.X+(b.Dx()-width)/2, b.Min.Y+(b.Dy()-height)/2
	}
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, src, b.Min, draw.Src)
	mask := image.NewUniform(color.Alpha{A: uint8((step.Opacity*255 + 50) / 100)})
	draw.DrawMask(dst, image.Rect(x, y, x+width, y+height), logo, logo.Bounds().Min, mask, image.Point{}, draw.Over)
	return dst, nil
}
