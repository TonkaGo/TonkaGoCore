// Package imaging implements the pure-Go image pipeline for thumbnails
// and image edits (ARCHITECTURE.md §8): decode PNG/JPEG/GIF, crop around
// a focus point, scale and re-encode. libvips (cgo) stays out so the
// binary keeps CGO_ENABLED=0.
package imaging

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"os/exec"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

// Operation describes one image edit.
type Operation struct {
	WatermarkImage image.Image
	// Rotate degrees clockwise (0/90/180/270); applied before crop.
	Rotate int
	// Crop rectangle in source pixels; empty keeps the full image.
	CropX, CropY, CropW, CropH int
	// Target size after the crop (0 keeps the cropped size).
	Width, Height int
	// Focus point in percent (0..100) for focus crops.
	FocusX, FocusY    float64
	Mode              string // focus | fit | stretch; empty preserves image-edit behavior
	Transformations   []core.ThumbnailTransform
	PipelineOnly      bool
	HighResolution    float64
	Format            string // jpeg | png
	Quality           int
	PreserveColor     bool
	ForceICC          bool
	PreserveMetadata  bool
	UseCropbox        bool
	PreserveAnimation bool
	RasterizeSVG      bool
	// Orientation is an EXIF orientation (2..8) normalized first, so the
	// pixels match what browsers show; FlipH/FlipV mirror after Rotate.
	Orientation  int
	FlipH, FlipV bool
	// Region pre-crops the (rotated) source in percent before every
	// other step (image editable crop); it replaces the asset crop box
	// and remaps the focus point into the region.
	Region Region
}

// Process reads an image, applies the operation and returns the encoded
// result.
func Process(data []byte, op Operation) ([]byte, error) {
	return ProcessContext(context.Background(), data, op)
}

func ProcessContext(ctx context.Context, data []byte, op Operation) ([]byte, error) {
	originalData := data
	if op.ForceICC && op.PreserveColor {
		return nil, fmt.Errorf("ICC conversion cannot retain the original ICC profile")
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil && op.RasterizeSVG && looksLikeSVG(data) {
		sanitized, width, height, sanitizeErr := SanitizeSVG(data)
		if sanitizeErr != nil {
			return nil, sanitizeErr
		}
		data, err = rasterizeSVG(ctx, sanitized, int(width), int(height))
		if err != nil {
			return nil, err
		}
		config = image.Config{Width: int(width), Height: int(height)}
	}
	if err != nil {
		return nil, fmt.Errorf("decode image dimensions: %w", err)
	}
	if err := validThumbnailDimensions(config.Width, config.Height); err != nil {
		return nil, fmt.Errorf("source image: %w", err)
	}
	if op.Format == "gif" && op.PreserveAnimation && op.Region.W == 0 {
		if animated, err := processAnimatedGIF(ctx, data, op, config.Width, config.Height); err != nil {
			return nil, err
		} else if animated != nil {
			return copyImageMetadata(ctx, originalData, animated, op.Format, op.PreserveMetadata, op.PreserveColor, op.ForceICC)
		}
	}
	if op.ForceICC {
		data, err = normalizeICCToSRGB(ctx, data)
		if err != nil {
			return nil, err
		}
	}
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	// Orientation, rotation and mirroring first (editor order): crop and
	// focus coordinates below address the transformed image.
	if op.Orientation > 1 {
		source, err = applyOrientation(source, op.Orientation)
		if err != nil {
			return nil, err
		}
	}
	if op.Rotate != 0 {
		rotated, err := rotateImage(source, op.Rotate)
		if err != nil {
			return nil, err
		}
		source = rotated
	}
	if op.FlipH {
		source = flipImage(source, true)
	}
	if op.FlipV {
		source = flipImage(source, false)
	}
	if op.Region.W > 0 || op.Region.H > 0 {
		if !op.Region.Valid() {
			return nil, fmt.Errorf("crop region is outside the image")
		}
		bounds := source.Bounds()
		x, y, w, h := RegionRect(bounds.Dx(), bounds.Dy(), op.Region)
		source = cropImage(source, bounds.Min.X+x, bounds.Min.Y+y, w, h)
		op.FocusX, op.FocusY = RemapFocus(op.FocusX, op.FocusY, op.Region)
		op.CropX, op.CropY, op.CropW, op.CropH = 0, 0, 0, 0
	}
	var mark *core.ThumbnailTransform
	if n := len(op.Transformations); n > 0 && op.Transformations[n-1].Type == "watermark" {
		mark = &op.Transformations[n-1]
		op.Transformations = op.Transformations[:n-1]
	}
	target := source
	if (op.CropW > 0 || op.CropH > 0) && (len(op.Transformations) > 0 || op.PipelineOnly) {
		bounds := source.Bounds()
		if op.CropW < 1 || op.CropH < 1 || op.CropX < 0 || op.CropY < 0 ||
			op.CropX >= bounds.Dx() || op.CropY >= bounds.Dy() ||
			op.CropW > bounds.Dx()-op.CropX || op.CropH > bounds.Dy()-op.CropY {
			return nil, fmt.Errorf("crop box is outside the image")
		}
		source = cropImage(source, bounds.Min.X+op.CropX, bounds.Min.Y+op.CropY, op.CropW, op.CropH)
		target = source
	}
	if len(op.Transformations) > 0 || op.PipelineOnly {
		target, err = ApplyThumbnailTransforms(source, op.Transformations, op.FocusX, op.FocusY)
		if err != nil {
			return nil, err
		}
		if op.HighResolution > 0 && op.HighResolution != 1 {
			width := max(1, int(math.Round(float64(target.Bounds().Dx())*op.HighResolution)))
			height := max(1, int(math.Round(float64(target.Bounds().Dy())*op.HighResolution)))
			if err := validThumbnailDimensions(width, height); err != nil {
				return nil, fmt.Errorf("high resolution: %w", err)
			}
			target = scaleImage(target, width, height)
		}
	} else {
		if op.Width > 0 && op.Height > 0 {
			if err := validThumbnailDimensions(op.Width, op.Height); err != nil {
				return nil, fmt.Errorf("target image: %w", err)
			}
		}
		bounds := source.Bounds()
		cropX, cropY := bounds.Min.X, bounds.Min.Y
		cropW, cropH := bounds.Dx(), bounds.Dy()

		// Image edits (no mode) may give one side only: the other one
		// follows the cropped aspect ratio instead of skipping the scale.
		if op.Mode == "" && (op.Width > 0) != (op.Height > 0) {
			sourceW, sourceH := float64(cropW), float64(cropH)
			if op.CropW > 0 && op.CropH > 0 {
				sourceW, sourceH = float64(op.CropW), float64(op.CropH)
			}
			if op.Width > 0 {
				op.Height = max(1, int(math.Round(float64(op.Width)*sourceH/sourceW)))
			} else {
				op.Width = max(1, int(math.Round(float64(op.Height)*sourceW/sourceH)))
			}
			if err := validThumbnailDimensions(op.Width, op.Height); err != nil {
				return nil, fmt.Errorf("target image: %w", err)
			}
		}
		if op.Mode == "fit" && op.Width > 0 && op.Height > 0 {
			ratio := min(float64(op.Width)/float64(cropW), float64(op.Height)/float64(cropH))
			op.Width = max(1, int(float64(cropW)*ratio))
			op.Height = max(1, int(float64(cropH)*ratio))
			op.FocusX, op.FocusY = 0, 0
		} else if op.Mode == "stretch" {
			op.FocusX, op.FocusY = 0, 0
		}

		if op.CropW > 0 && op.CropH > 0 {
			if op.CropX < 0 || op.CropY < 0 || op.CropX >= bounds.Dx() || op.CropY >= bounds.Dy() ||
				op.CropW > bounds.Dx()-op.CropX || op.CropH > bounds.Dy()-op.CropY {
				return nil, fmt.Errorf("crop rectangle is outside the image")
			}
			cropX = bounds.Min.X + op.CropX
			cropY = bounds.Min.Y + op.CropY
			cropW = op.CropW
			cropH = op.CropH
		} else if op.Mode == "focus" || op.FocusX > 0 || op.FocusY > 0 {
			if op.Width > 0 && op.Height > 0 {
				cropW, cropH = focusCropSize(bounds.Dx(), bounds.Dy(), op.Width, op.Height)
				cropX = bounds.Min.X + focusOffset(bounds.Dx(), cropW, op.FocusX)
				cropY = bounds.Min.Y + focusOffset(bounds.Dy(), cropH, op.FocusY)
			}
		}
		cropped := cropImage(source, cropX, cropY, cropW, cropH)

		target = cropped
		if op.Width > 0 && op.Height > 0 {
			if cropped.Bounds().Dx() != op.Width || cropped.Bounds().Dy() != op.Height {
				target = scaleImage(cropped, op.Width, op.Height)
			}
		}
	}

	if mark != nil {
		target, err = applyWatermark(target, *mark, op.WatermarkImage, op.HighResolution)
		if err != nil {
			return nil, fmt.Errorf("watermark: %w", err)
		}
	}
	var out bytes.Buffer
	switch op.Format {
	case "png":
		encoder := png.Encoder{CompressionLevel: png.DefaultCompression}
		if err := encoder.Encode(&out, target); err != nil {
			return nil, fmt.Errorf("encode png: %w", err)
		}
	case "webp":
		// The Go stdlib cannot encode webp; the cwebp binary from the
		// Debian webp package does it lossy with the requested quality.
		// Without the binary (local dev without Docker) the caller
		// falls back to jpeg via WebpAvailable().
		encoded, err := encodeWebp(ctx, target, op.Quality)
		if err != nil {
			return nil, fmt.Errorf("encode webp: %w", err)
		}
		out.Write(encoded)
	case "gif":
		if err := gif.Encode(&out, target, nil); err != nil {
			return nil, fmt.Errorf("encode gif: %w", err)
		}
	case "tiff":
		if err := tiff.Encode(&out, target, nil); err != nil {
			return nil, fmt.Errorf("encode tiff: %w", err)
		}
	case "avif":
		encoded, err := encodeAVIF(ctx, target, op.Quality)
		if err != nil {
			return nil, fmt.Errorf("encode avif: %w", err)
		}
		out.Write(encoded)
	case "jpeg", "":
		quality := op.Quality
		if quality <= 0 || quality > 100 {
			quality = 82
		}
		if err := jpeg.Encode(&out, target, &jpeg.Options{Quality: quality}); err != nil {
			return nil, fmt.Errorf("encode jpeg: %w", err)
		}
	default:
		return nil, fmt.Errorf("unsupported image output format %q", op.Format)
	}
	return copyImageMetadata(ctx, originalData, out.Bytes(), op.Format, op.PreserveMetadata, op.PreserveColor, op.ForceICC)
}

// DecodeDimensions reads the pixel size of an image buffer.
func DecodeDimensions(data []byte) (int, int, error) {
	source, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, fmt.Errorf("decode dimensions: %w", err)
	}
	if err := validThumbnailDimensions(source.Width, source.Height); err != nil {
		return 0, 0, err
	}
	return source.Width, source.Height, nil
}

// Supported reports whether the buffer decodes with this package
// (PNG, JPEG, GIF).
func Supported(data []byte) bool {
	if _, _, err := DecodeDimensions(data); err != nil {
		return false
	}
	_, _, err := image.Decode(bytes.NewReader(data))
	return err == nil
}

// ReadGIF re-decodes a GIF explicitly (the generic decoder handles it,
// this exists for clarity in tests).
func ReadGIF(data []byte) (*gif.GIF, error) {
	return gif.DecodeAll(bytes.NewReader(data))
}

func clamp(value, min, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

// focusCropSize computes the largest crop rectangle with the target
// aspect ratio that fits into the source.
func focusCropSize(srcW, srcH, targetW, targetH int) (int, int) {
	srcRatio := float64(srcW) / float64(srcH)
	targetRatio := float64(targetW) / float64(targetH)
	if srcRatio > targetRatio {
		return max(1, int(float64(srcH)*targetRatio)), srcH
	}
	return srcW, max(1, int(float64(srcW)/targetRatio))
}

// focusOffset places the crop rectangle so the focus point sits at the
// same relative position inside the crop.
func focusOffset(sourceSize, cropSize int, focusPercent float64) int {
	if cropSize >= sourceSize {
		return 0
	}
	focus := focusPercent / 100 * float64(sourceSize)
	offset := int(focus - float64(cropSize)/2)
	return clamp(offset, 0, sourceSize-cropSize)
}

// rotateImage rotates by quarter turns clockwise (90/180/270; other
// multiples of 90 are normalized). Lossless pixel remapping.
func rotateImage(source image.Image, degrees int) (image.Image, error) {
	turns := ((degrees % 360) + 360) % 360
	bounds := source.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if turns == 0 {
		return source, nil
	}
	var dstW, dstH int
	switch turns {
	case 90, 270:
		dstW, dstH = h, w
	case 180:
		dstW, dstH = w, h
	default:
		return nil, fmt.Errorf("rotation must be a multiple of 90 degrees")
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch turns {
			case 90: // clockwise: (x,y) -> (h-1-y, x)
				dx, dy = h-1-y, x
			case 180:
				dx, dy = w-1-x, h-1-y
			case 270:
				dx, dy = y, w-1-x
			}
			dst.Set(dx, dy, source.At(bounds.Min.X+x, bounds.Min.Y+y))
		}
	}
	return dst, nil
}

func cropImage(source image.Image, x, y, w, h int) image.Image {
	if x == source.Bounds().Min.X && y == source.Bounds().Min.Y &&
		w == source.Bounds().Dx() && h == source.Bounds().Dy() {
		return source
	}
	type subImager interface {
		SubImage(rect image.Rectangle) image.Image
	}
	if sub, ok := source.(subImager); ok {
		return sub.SubImage(image.Rect(x, y, x+w, y+h))
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.Draw(dst, dst.Bounds(), source, image.Pt(x, y), xdraw.Src)
	return dst
}

// maxScaleIntermediate bounds the kernel scaler's intermediate buffer
// (target width × source height cells of 32 bytes, ≈ 1.5 GiB). Beyond
// it the buffer-free bilinear scaler runs instead: an extreme aspect
// ratio must not make the process allocate terabytes.
const maxScaleIntermediate = 48 << 20

func scaleImage(source image.Image, width, height int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	if int64(width)*int64(source.Bounds().Dy()) > maxScaleIntermediate {
		xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), source, source.Bounds(), xdraw.Src, nil)
		return dst
	}
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), source, source.Bounds(), xdraw.Src, nil)
	return dst
}

// encodeWebp pipes the encoded temporary PNG through the cwebp binary
// (Debian package webp; installed in the runtime image).
func encodeWebp(ctx context.Context, source image.Image, quality int) ([]byte, error) {
	cwebp, err := exec.LookPath("cwebp")
	if err != nil {
		return nil, fmt.Errorf("cwebp not installed: %w", err)
	}
	if quality <= 0 || quality > 100 {
		quality = 82
	}
	var pngBuffer bytes.Buffer
	if err := png.Encode(&pngBuffer, source); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	command := exec.CommandContext(ctx, cwebp, "-quiet", "-q", fmt.Sprint(quality), "-o", "-", "--", "-")
	command.Stdin = &pngBuffer
	var webpBuffer bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &webpBuffer
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return nil, fmt.Errorf("cwebp: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return webpBuffer.Bytes(), nil
}

// WebpAvailable reports whether the cwebp encoder exists on this host.
func WebpAvailable() bool {
	_, err := exec.LookPath("cwebp")
	return err == nil
}
