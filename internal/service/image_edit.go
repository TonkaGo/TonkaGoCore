package service

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/imaging"
)

// editOutputFormat keeps the format of an edited image: the encoder
// format and the storage extension. Formats without an encoder here
// fall back to PNG.
func editOutputFormat(mimeType string) (format, extension string) {
	switch mimeType {
	case "image/jpeg":
		return "jpeg", "jpeg"
	case "image/gif":
		return "gif", "gif"
	case "image/tiff":
		return "tiff", "tiff"
	case "image/webp":
		if imaging.WebpAvailable() {
			return "webp", "webp"
		}
	}
	return "png", "png"
}

// imageOrientation reads the EXIF orientation (1..8) with exiftool;
// 1 when the tool or the tag is missing.
func imageOrientation(ctx context.Context, data []byte) int {
	exiftool, err := exec.LookPath("exiftool")
	if err != nil {
		return 1
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exiftool, "-n", "-s3", "-Orientation", "-")
	cmd.Stdin = bytes.NewReader(data)
	output, err := cmd.Output()
	if err != nil {
		return 1
	}
	value, err := strconv.Atoi(strings.TrimSpace(string(output)))
	if err != nil || value < 1 || value > 8 {
		return 1
	}
	return value
}

// editedImageMetadata moves the focus point (percent of the upright
// source, sourceWidth x sourceHeight) through rotation, mirroring and
// crop of an edit. A focus outside the crop is dropped, like the asset
// crop box (it addressed the old pixels).
func editedImageMetadata(metadata json.RawMessage, op core.ImageEditOperation, rotate, sourceWidth, sourceHeight int) json.RawMessage {
	if len(metadata) == 0 {
		return metadata
	}
	var fields map[string]any
	if err := json.Unmarshal(metadata, &fields); err != nil {
		return metadata
	}
	_, hadCropBox := fields["crop_box"]
	delete(fields, "crop_box")
	focusX, okX := fields["focus_x"].(float64)
	focusY, okY := fields["focus_y"].(float64)
	if okX || okY {
		if !okX {
			focusX = 50
		}
		if !okY {
			focusY = 50
		}
		width, height := float64(sourceWidth), float64(sourceHeight)
		switch rotate {
		case 90:
			focusX, focusY = 100-focusY, focusX
			width, height = height, width
		case 180:
			focusX, focusY = 100-focusX, 100-focusY
		case 270:
			focusX, focusY = focusY, 100-focusX
			width, height = height, width
		}
		if op.FlipH {
			focusX = 100 - focusX
		}
		if op.FlipV {
			focusY = 100 - focusY
		}
		keep := true
		if op.CropW > 0 && op.CropH > 0 && width > 0 && height > 0 {
			x := (focusX/100*width - float64(op.CropX)) / float64(op.CropW) * 100
			y := (focusY/100*height - float64(op.CropY)) / float64(op.CropH) * 100
			keep = x >= 0 && x <= 100 && y >= 0 && y <= 100
			focusX, focusY = x, y
		}
		if keep {
			fields["focus_x"] = math.Round(focusX*10) / 10
			fields["focus_y"] = math.Round(focusY*10) / 10
		} else {
			delete(fields, "focus_x")
			delete(fields, "focus_y")
		}
	} else if !hadCropBox {
		return metadata
	}
	encoded, err := json.Marshal(fields)
	if err != nil {
		return metadata
	}
	return encoded
}
