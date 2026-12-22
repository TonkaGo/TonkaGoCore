package imaging

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// maxThumbnailPixels bounds decode/transform work (DoS guard). Modern
// cameras easily exceed 64 MP (e.g. 11656×8742 ≈ 102 MP); the pipeline
// downscales on decode, so 150 MP keeps thumbnails available for
// large photos without unbounded work.
const maxThumbnailPixels = 150_000_000

// maxThumbnailSide bounds a single side (the JPEG limit): an extreme
// aspect ratio within the pixel budget (1 × 10,000,000) would otherwise
// blow up the scaler's intermediate buffer.
const maxThumbnailSide = 65_535

// ApplyThumbnailTransforms applies the configured operations in order.
func ApplyThumbnailTransforms(source image.Image, steps []core.ThumbnailTransform, focusX, focusY float64) (image.Image, error) {
	current := source
	for _, step := range steps {
		var err error
		current, err = applyThumbnailTransform(current, step, focusX, focusY)
		if err != nil {
			return nil, fmt.Errorf("thumbnail transform %q: %w", step.Type, err)
		}
	}
	return current, nil
}

func applyThumbnailTransform(source image.Image, step core.ThumbnailTransform, focusX, focusY float64) (image.Image, error) {
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width < 1 || height < 1 || width > maxThumbnailPixels/height {
		return nil, fmt.Errorf("invalid source dimensions")
	}
	switch step.Type {
	case "cover":
		if err := validThumbnailDimensions(step.Width, step.Height); err != nil {
			return nil, err
		}
		cropW, cropH := focusCropSize(width, height, step.Width, step.Height)
		cropped := cropImage(source, bounds.Min.X+focusOffset(width, cropW, focusX), bounds.Min.Y+focusOffset(height, cropH, focusY), cropW, cropH)
		return scaleImage(cropped, step.Width, step.Height), nil
	case "resize", "contain", "scale_width", "scale_height":
		targetW, targetH := step.Width, step.Height
		switch step.Type {
		case "scale_width":
			if targetW < 1 {
				return nil, fmt.Errorf("width must be positive")
			}
			targetH = max(1, int(math.Round(float64(height)*float64(targetW)/float64(width))))
		case "scale_height":
			if targetH < 1 {
				return nil, fmt.Errorf("height must be positive")
			}
			targetW = max(1, int(math.Round(float64(width)*float64(targetH)/float64(height))))
		case "contain":
			if err := validThumbnailDimensions(targetW, targetH); err != nil {
				return nil, err
			}
			ratio := min(float64(targetW)/float64(width), float64(targetH)/float64(height))
			targetW = max(1, int(math.Round(float64(width)*ratio)))
			targetH = max(1, int(math.Round(float64(height)*ratio)))
		}
		if err := validThumbnailDimensions(targetW, targetH); err != nil {
			return nil, err
		}
		return scaleImage(source, targetW, targetH), nil
	case "crop":
		if step.X < 0 || step.Y < 0 || step.Width < 1 || step.Height < 1 ||
			step.X >= width || step.Y >= height || step.Width > width-step.X || step.Height > height-step.Y {
			return nil, fmt.Errorf("crop rectangle is outside the image")
		}
		return cropImage(source, bounds.Min.X+step.X, bounds.Min.Y+step.Y, step.Width, step.Height), nil
	case "trim":
		background := color.NRGBAModel.Convert(source.At(bounds.Min.X, bounds.Min.Y)).(color.NRGBA)
		minX, minY, maxX, maxY := bounds.Max.X, bounds.Max.Y, bounds.Min.X-1, bounds.Min.Y-1
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				if color.NRGBAModel.Convert(source.At(x, y)).(color.NRGBA) != background {
					minX, minY = min(minX, x), min(minY, y)
					maxX, maxY = max(maxX, x), max(maxY, y)
				}
			}
		}
		if maxX < minX {
			return source, nil
		}
		return cropImage(source, minX, minY, maxX-minX+1, maxY-minY+1), nil
	case "grayscale", "sepia":
		dst := image.NewNRGBA(image.Rect(0, 0, width, height))
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				c := color.NRGBAModel.Convert(source.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
				r, g, b := float64(c.R), float64(c.G), float64(c.B)
				if step.Type == "grayscale" {
					v := uint8(math.Round(0.299*r + 0.587*g + 0.114*b))
					dst.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: c.A})
				} else {
					dst.SetNRGBA(x, y, color.NRGBA{
						R: uint8(min(255, math.Round(.393*r+.769*g+.189*b))),
						G: uint8(min(255, math.Round(.349*r+.686*g+.168*b))),
						B: uint8(min(255, math.Round(.272*r+.534*g+.131*b))), A: c.A,
					})
				}
			}
		}
		return dst, nil
	case "sharpen":
		dst := image.NewNRGBA(image.Rect(0, 0, width, height))
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				center := color.NRGBAModel.Convert(source.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
				channels := [3]int{int(center.R) * 5, int(center.G) * 5, int(center.B) * 5}
				for _, offset := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
					px := clamp(x+offset[0], 0, width-1)
					py := clamp(y+offset[1], 0, height-1)
					c := color.NRGBAModel.Convert(source.At(bounds.Min.X+px, bounds.Min.Y+py)).(color.NRGBA)
					channels[0] -= int(c.R)
					channels[1] -= int(c.G)
					channels[2] -= int(c.B)
				}
				dst.SetNRGBA(x, y, color.NRGBA{R: uint8(clamp(channels[0], 0, 255)), G: uint8(clamp(channels[1], 0, 255)), B: uint8(clamp(channels[2], 0, 255)), A: center.A})
			}
		}
		return dst, nil
	default:
		return nil, fmt.Errorf("unsupported transformation")
	}
}

func validThumbnailDimensions(width, height int) error {
	if width < 1 || height < 1 || width > maxThumbnailSide || height > maxThumbnailSide || width > maxThumbnailPixels/height {
		return fmt.Errorf("invalid thumbnail dimensions")
	}
	return nil
}
