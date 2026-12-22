package service

import (
	"encoding/json"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestEditedImageMetadataMovesTheFocusPoint(t *testing.T) {
	focus := func(raw json.RawMessage) (float64, float64, bool) {
		var fields map[string]any
		_ = json.Unmarshal(raw, &fields)
		x, okX := fields["focus_x"].(float64)
		y, okY := fields["focus_y"].(float64)
		return x, y, okX && okY
	}
	source := json.RawMessage(`{"alt":{"de":"Berg"},"focus_x":25,"focus_y":40,"crop_box":{"x":1,"y":1,"width":5,"height":5}}`)

	// 90° clockwise: (25,40) → (60,25); the crop box is dropped.
	rotated := editedImageMetadata(source, core.ImageEditOperation{}, 90, 400, 200)
	if x, y, ok := focus(rotated); !ok || x != 60 || y != 25 {
		t.Fatalf("rotated focus = %v,%v (%s)", x, y, rotated)
	}
	if string(rotated) == string(source) || json.Valid(rotated) == false {
		t.Fatalf("metadata not rewritten: %s", rotated)
	}
	var fields map[string]any
	_ = json.Unmarshal(rotated, &fields)
	if _, ok := fields["crop_box"]; ok || fields["alt"] == nil {
		t.Fatalf("crop box kept or other fields lost: %s", rotated)
	}

	// Mirror + crop: x 25 → 75 (300 px of 400); crop 200..400 → 50 %.
	cropped := editedImageMetadata(source, core.ImageEditOperation{FlipH: true, CropX: 200, CropY: 0, CropW: 200, CropH: 200}, 0, 400, 200)
	if x, y, ok := focus(cropped); !ok || x != 50 || y != 40 {
		t.Fatalf("cropped focus = %v,%v (%s)", x, y, cropped)
	}

	// Focus outside the crop disappears.
	outside := editedImageMetadata(source, core.ImageEditOperation{CropX: 300, CropY: 0, CropW: 100, CropH: 200}, 0, 400, 200)
	if _, _, ok := focus(outside); ok {
		t.Fatalf("focus outside the crop kept: %s", outside)
	}
}

func TestEditOutputFormatKeepsTheFileType(t *testing.T) {
	for mime, want := range map[string]string{"image/jpeg": "jpeg", "image/png": "png", "image/gif": "gif", "image/svg+xml": "png"} {
		if format, _ := editOutputFormat(mime); format != want {
			t.Errorf("%s → %s, want %s", mime, format, want)
		}
	}
}
