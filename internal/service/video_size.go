package service

import "math"

// videoTargetSize derives the rendition size from the configured box and the
// source size. Only one dimension given: the other follows the aspect ratio.
// Nothing is upscaled beyond the source (scaled by highResolution, which
// multiplies the target like for images).
func videoTargetSize(srcW, srcH, wantW, wantH int, highResolution float64) (int, int) {
	if highResolution == 0 {
		highResolution = 1
	}
	if srcW < 1 || srcH < 1 {
		return wantW, wantH
	}
	// A configured box with both sides is used as given: the scale mode
	// (fit, focus, stretch) decides how the source fills it.
	if wantW > 0 && wantH > 0 {
		return int(float64(wantW) * highResolution), int(float64(wantH) * highResolution)
	}
	maxW := int(float64(srcW) * highResolution)
	maxH := int(float64(srcH) * highResolution)
	w, h := wantW, wantH
	switch {
	case w == 0 && h == 0:
		return maxW, maxH
	case h == 0:
		h = srcH * w / srcW
	case w == 0:
		w = srcW * h / srcH
	}
	// Derived side: retina multiplies the target, the aspect ratio is kept
	// and the result never exceeds the source (times highResolution).
	w = int(float64(w) * highResolution)
	h = int(float64(h) * highResolution)
	if w > maxW || h > maxH {
		scale := float64(maxW) / float64(w)
		if other := float64(maxH) / float64(h); other < scale {
			scale = other
		}
		w = int(math.Round(float64(w) * scale))
		h = int(math.Round(float64(h) * scale))
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return w, h
}
