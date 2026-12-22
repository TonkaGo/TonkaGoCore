package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/imaging"
)

// Image editable crops render server-side (like a crop transformation in
// front of the thumbnail config). The region travels in the rendition
// URL, signed with the session secret: only regions the renderer wrote
// are accepted, so nobody can fill the cache with arbitrary crops.

const (
	thumbnailRegionParam     = "region"
	thumbnailRegionSignParam = "rs"
)

func regionOrZero(region *imaging.Region) imaging.Region {
	if region == nil {
		return imaging.Region{}
	}
	return *region
}

// roundRegion keeps two decimals (the URL form), so the signed text and
// the rendered region are the same numbers.
func roundRegion(region imaging.Region) imaging.Region {
	round := func(value float64) float64 { return math.Round(value*100) / 100 }
	return imaging.Region{X: round(region.X), Y: round(region.Y), W: round(region.W), H: round(region.H)}
}

func regionText(region imaging.Region) string {
	format := func(value float64) string { return strconv.FormatFloat(value, 'f', -1, 64) }
	return format(region.X) + "," + format(region.Y) + "," + format(region.W) + "," + format(region.H)
}

func regionSignature(secret string, assetID int64, configName, text string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "thumbnail-region\x00%d\x00%s\x00%s", assetID, configName, text)
	return hex.EncodeToString(mac.Sum(nil))[:24]
}

// ThumbnailRegionQuery is the query ("region=…&rs=…") that asks a
// rendition URL for the given crop. Empty for no or an invalid region.
func ThumbnailRegionQuery(secret string, assetID int64, configName string, region *imaging.Region) string {
	if region == nil || secret == "" {
		return ""
	}
	rounded := roundRegion(*region)
	if !rounded.Valid() {
		return ""
	}
	text := regionText(rounded)
	values := url.Values{}
	values.Set(thumbnailRegionParam, text)
	values.Set(thumbnailRegionSignParam, regionSignature(secret, assetID, configName, text))
	return values.Encode()
}

// ParseThumbnailRegion reads a signed region from a rendition request.
// No region gives nil; a malformed or unsigned one is ErrInvalid.
func ParseThumbnailRegion(secret string, assetID int64, configName string, query url.Values) (*imaging.Region, error) {
	text := query.Get(thumbnailRegionParam)
	if text == "" {
		return nil, nil
	}
	signature := query.Get(thumbnailRegionSignParam)
	if secret == "" || !hmac.Equal([]byte(signature), []byte(regionSignature(secret, assetID, configName, text))) {
		return nil, fmt.Errorf("%w: unsigned crop region", core.ErrInvalid)
	}
	parts := strings.Split(text, ",")
	if len(parts) != 4 {
		return nil, fmt.Errorf("%w: invalid crop region", core.ErrInvalid)
	}
	values := make([]float64, 4)
	for index, part := range parts {
		value, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid crop region", core.ErrInvalid)
		}
		values[index] = value
	}
	region := imaging.Region{X: values[0], Y: values[1], W: values[2], H: values[3]}
	if !region.Valid() {
		return nil, fmt.Errorf("%w: invalid crop region", core.ErrInvalid)
	}
	return &region, nil
}

// ThumbnailFrame is the part of the original image (percent) a
// rendition shows: the editable crop, narrowed by the focus crop of a
// fixed-size focus config. Overlays (markers, hotspots) are stored on
// the original and placed on the rendition through it. A nil config
// stands for the original file. Configs with transformation pipelines
// keep the region (their geometry is not predictable here).
func ThumbnailFrame(config *core.ThumbnailConfig, asset core.Asset, region *imaging.Region) imaging.Region {
	frame := imaging.Region{X: 0, Y: 0, W: 100, H: 100}
	if region != nil && region.Valid() {
		frame = roundRegion(*region)
	}
	if config == nil || len(config.Transformations) > 0 || (config.PipelineOnly != nil && *config.PipelineOnly) ||
		config.Width < 1 || config.Height < 1 || asset.Width == nil || asset.Height == nil || *asset.Width < 1 || *asset.Height < 1 {
		return frame
	}
	focusX, focusY := focusFromMetadata(asset.Metadata)
	if config.Mode == core.ThumbnailModeFit || config.Mode == "stretch" {
		return frame
	}
	if config.Mode != core.ThumbnailModeFocus && focusX == 0 && focusY == 0 {
		return frame
	}
	if region == nil && config.UseCropbox {
		if box, err := cropboxFromMetadata(asset.Metadata); err != nil || box.CropW > 0 {
			return frame // asset crop box: geometry of the box, not predictable here
		}
	}
	width, height := int(*asset.Width), int(*asset.Height)
	_, _, regionW, regionH := imaging.RegionRect(width, height, frame)
	if region != nil {
		focusX, focusY = imaging.RemapFocus(focusX, focusY, frame)
	}
	x, y, w, h := imaging.FocusCropRect(regionW, regionH, config.Width, config.Height, focusX, focusY)
	return imaging.Region{
		X: frame.X + float64(x)/float64(regionW)*frame.W,
		Y: frame.Y + float64(y)/float64(regionH)*frame.H,
		W: float64(w) / float64(regionW) * frame.W,
		H: float64(h) / float64(regionH) * frame.H,
	}
}

// ImageRegionSupport resolves image editable crops for a renderer
// (render.ImageRegionSupport). defaultConfig names the thumbnail config
// an editable without one renders with ("" = the original file, as in
// the studio preview); the original file ("content") cannot crop
// server-side, there the renderer keeps its CSS crop.
func ImageRegionSupport(state *AppState, secret, defaultConfig string) func(context.Context, string, string, *imaging.Region) (string, imaging.Region, error) {
	return func(ctx context.Context, assetID, thumbnail string, region *imaging.Region) (string, imaging.Region, error) {
		full := imaging.Region{X: 0, Y: 0, W: 100, H: 100}
		if thumbnail == "" {
			thumbnail = defaultConfig
		}
		if thumbnail == "" || thumbnail == "content" || state == nil || state.Thumbnails == nil || state.Assets == nil {
			return "", full, nil
		}
		id, err := strconv.ParseInt(assetID, 10, 64)
		if err != nil || id < 1 {
			return "", full, fmt.Errorf("invalid image asset ID %q", assetID)
		}
		config, err := state.Thumbnails.GetByName(ctx, thumbnail)
		if err != nil {
			return "", full, fmt.Errorf("get thumbnail config %q: %w", thumbnail, err)
		}
		if config == nil {
			return "", full, fmt.Errorf("thumbnail config %q not found", thumbnail)
		}
		asset, err := state.Assets.Get(ctx, core.UserAccess{IsAdmin: true}, id)
		if err != nil {
			return "", full, fmt.Errorf("get image asset: %w", err)
		}
		if asset == nil {
			return "", full, nil
		}
		return ThumbnailRegionQuery(secret, id, thumbnail, region), ThumbnailFrame(config, *asset, region), nil
	}
}
