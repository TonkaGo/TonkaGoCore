package imaging

import (
	"image"
	"runtime"
	"testing"
)

func TestValidThumbnailDimensionsCapsEachSide(t *testing.T) {
	if err := validThumbnailDimensions(1, 10_000_000); err == nil {
		t.Fatal("1 × 10,000,000 accepted")
	}
	if err := validThumbnailDimensions(maxThumbnailSide+1, 1); err == nil {
		t.Fatal("side above the cap accepted")
	}
	if err := validThumbnailDimensions(11656, 8742); err != nil {
		t.Fatalf("large camera photo rejected: %v", err)
	}
}

// A tall source scaled to a wide target must not allocate the kernel
// scaler's target-width × source-height buffer.
func TestScaleImageExtremeRatioUsesBufferFreeScaler(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 1, 60_000))
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	scaled := scaleImage(source, 8192, 1)
	runtime.ReadMemStats(&after)
	if scaled.Bounds().Dx() != 8192 || scaled.Bounds().Dy() != 1 {
		t.Fatalf("bounds %v", scaled.Bounds())
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 64<<20 {
		t.Fatalf("allocated %d bytes, want the buffer-free path", allocated)
	}
}
