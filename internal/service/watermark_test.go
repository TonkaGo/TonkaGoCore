package service

import (
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"testing"
)

func TestWatermarkValidation(t *testing.T) {
	mark := core.ThumbnailTransform{Type: "watermark", Position: "center", Text: "©", Size: 20, Opacity: 100}
	if !validThumbnailTransformations([]core.ThumbnailTransform{mark}) {
		t.Fatal("valid text rejected")
	}
	if validThumbnailTransformations([]core.ThumbnailTransform{mark, {Type: "trim"}}) {
		t.Fatal("non-final mark accepted")
	}
	for _, change := range []func(*core.ThumbnailTransform){
		func(m *core.ThumbnailTransform) { m.Opacity = 101 },
		func(m *core.ThumbnailTransform) { m.Margin = -1 },
		func(m *core.ThumbnailTransform) { m.AssetID = 2 },
		func(m *core.ThumbnailTransform) { m.Position = "unknown" },
		func(m *core.ThumbnailTransform) { m.Text = " " },
		func(m *core.ThumbnailTransform) { m.Size = 0 },
	} {
		invalid := mark
		change(&invalid)
		if validThumbnailTransformations([]core.ThumbnailTransform{invalid}) {
			t.Fatalf("accepted %+v", invalid)
		}
	}
}
