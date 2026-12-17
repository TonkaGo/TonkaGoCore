package imaging

import (
	"image"
	"math"

	xdraw "golang.org/x/image/draw"
)

// Region is a rectangle in percent (0..100) of an image: the pre-crop
// of an image editable ("crop" in the editor), applied to the source
// before the thumbnail config runs.
type Region struct {
	X, Y, W, H float64
}

// Valid reports whether the region lies inside the image and is not empty.
func (r Region) Valid() bool {
	for _, value := range []float64{r.X, r.Y, r.W, r.H} {
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 100 {
			return false
		}
	}
	return r.W > 0 && r.H > 0 && r.X+r.W <= 100.0001 && r.Y+r.H <= 100.0001
}

// RegionRect converts a percent region to a pixel rectangle inside a
// width x height image (at least one pixel, never past the edges).
func RegionRect(width, height int, region Region) (x, y, w, h int) {
	x = clamp(int(math.Round(region.X/100*float64(width))), 0, max(0, width-1))
	y = clamp(int(math.Round(region.Y/100*float64(height))), 0, max(0, height-1))
	w = clamp(int(math.Round(region.W/100*float64(width))), 1, width-x)
	h = clamp(int(math.Round(region.H/100*float64(height))), 1, height-y)
	return x, y, w, h
}

// RemapFocus moves a focus point (percent of the full image) into the
// coordinates of a region. "No focus point" (0, 0) stays unset; a focus
// outside the region snaps to its nearest edge.
func RemapFocus(focusX, focusY float64, region Region) (float64, float64) {
	if focusX == 0 && focusY == 0 {
		return 0, 0
	}
	remap := func(value, start, size float64) float64 {
		return math.Max(0.01, math.Min(100, (value-start)/size*100))
	}
	return remap(focusX, region.X, region.W), remap(focusY, region.Y, region.H)
}

// FocusCropRect is the source rectangle a focus-mode thumbnail of
// targetW x targetH shows of a srcW x srcH image (same math as the
// pipeline, so overlays can be placed on the rendition).
func FocusCropRect(srcW, srcH, targetW, targetH int, focusX, focusY float64) (x, y, w, h int) {
	if srcW < 1 || srcH < 1 || targetW < 1 || targetH < 1 {
		return 0, 0, max(srcW, 1), max(srcH, 1)
	}
	w, h = focusCropSize(srcW, srcH, targetW, targetH)
	return focusOffset(srcW, w, focusX), focusOffset(srcH, h, focusY), w, h
}

// flipImage mirrors an image horizontally (or vertically) on an RGBA
// copy, swapping whole pixels / rows.
func flipImage(source image.Image, horizontal bool) image.Image {
	bounds := source.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.Draw(dst, dst.Bounds(), source, bounds.Min, xdraw.Src)
	stride := dst.Stride
	pix := dst.Pix
	if horizontal {
		for y := 0; y < h; y++ {
			row := pix[y*stride : y*stride+w*4]
			for left, right := 0, w-1; left < right; left, right = left+1, right-1 {
				l, r := left*4, right*4
				row[l], row[l+1], row[l+2], row[l+3], row[r], row[r+1], row[r+2], row[r+3] =
					row[r], row[r+1], row[r+2], row[r+3], row[l], row[l+1], row[l+2], row[l+3]
			}
		}
		return dst
	}
	buffer := make([]byte, w*4)
	for top, bottom := 0, h-1; top < bottom; top, bottom = top+1, bottom-1 {
		a := pix[top*stride : top*stride+w*4]
		b := pix[bottom*stride : bottom*stride+w*4]
		copy(buffer, a)
		copy(a, b)
		copy(b, buffer)
	}
	return dst
}

// applyOrientation turns stored pixels upright for an EXIF orientation
// (1 = as stored; 2..8 mirrored and/or rotated).
func applyOrientation(source image.Image, orientation int) (image.Image, error) {
	rotate := func(degrees int) (image.Image, error) { return rotateImage(source, degrees) }
	switch orientation {
	case 2:
		return flipImage(source, true), nil
	case 3:
		return rotate(180)
	case 4:
		return flipImage(source, false), nil
	case 5: // transpose: rotate 90 CW, then mirror horizontally
		rotated, err := rotate(90)
		if err != nil {
			return nil, err
		}
		return flipImage(rotated, true), nil
	case 6:
		return rotate(90)
	case 7: // transverse: rotate 90 CW, then mirror vertically
		rotated, err := rotate(90)
		if err != nil {
			return nil, err
		}
		return flipImage(rotated, false), nil
	case 8:
		return rotate(270)
	default:
		return source, nil
	}
}
