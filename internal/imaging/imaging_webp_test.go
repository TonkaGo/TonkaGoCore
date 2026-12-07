package imaging

import (
	"image/color"
	"runtime"
	"testing"
)

// TestProcessWebp runs only on hosts with the cwebp encoder (the Docker
// runtime image installs the Debian webp package); elsewhere it is a
// no-op.
func TestProcessWebp(t *testing.T) {
	if runtime.GOOS != "linux" || !WebpAvailable() {
		t.Skip("cwebp not available on this host")
	}
	source := solid(8, 8, color.RGBA{R: 255, A: 255})
	out, err := Process(source, Operation{Width: 4, Height: 4, Format: "webp", Quality: 80})
	if err != nil {
		t.Fatalf("webp process: %v", err)
	}
	// RIFF..WEBP magic.
	if len(out) < 12 || string(out[0:4]) != "RIFF" || string(out[8:12]) != "WEBP" {
		t.Fatalf("webp magic missing: % x", out[:minInt(len(out), 12)])
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
