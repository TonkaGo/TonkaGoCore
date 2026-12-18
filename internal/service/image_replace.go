package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/events"
	"github.com/tonkago/tonkago/internal/hooks"
	"github.com/tonkago/tonkago/internal/imaging"
)

// Limits for images bundles read for an external edit (e.g. AI image
// editing) and store back as a new version.
const (
	// MaxReplaceImageBytes bounds the encoded image a bundle hands back.
	MaxReplaceImageBytes = 40 << 20
	// maxEditImageSide caps the long side of an image handed to a bundle.
	maxEditImageSide = 8192
)

// ImageForEdit returns an image asset as upright pixels (EXIF
// orientation applied, metadata stripped), encoded as PNG and scaled
// down so the long side is at most maxSide (0 = maxEditImageSide). It
// needs the view right; the bytes leave the core only through the
// calling bundle (e.g. to an AI provider the admin configured).
func (s *AssetService) ImageForEdit(ctx context.Context, access core.UserAccess, id int64, maxSide int) ([]byte, int, int, error) {
	asset, err := s.Get(ctx, access, id)
	if err != nil {
		return nil, 0, 0, err
	}
	if asset == nil {
		return nil, 0, 0, core.ErrNotFound
	}
	if asset.Type != core.AssetTypeImage || asset.MimeType == "image/svg+xml" {
		return nil, 0, 0, fmt.Errorf("%w: nur Rasterbilder können bearbeitet werden", core.ErrConflict)
	}
	reader, err := s.binary.Open(ctx, asset.StorageKey)
	if err != nil {
		return nil, 0, 0, err
	}
	source, err := readImageSource(reader, asset.SizeBytes)
	_ = reader.Close()
	if err != nil {
		return nil, 0, 0, err
	}
	if maxSide <= 0 || maxSide > maxEditImageSide {
		maxSide = maxEditImageSide
	}
	orientation := imageOrientation(ctx, source)
	width, height, err := imaging.DecodeDimensions(source)
	if err != nil {
		return nil, 0, 0, err
	}
	if orientation >= 5 {
		width, height = height, width
	}
	targetW, targetH := fitLongSide(width, height, maxSide)
	op := imaging.Operation{Orientation: orientation, Format: "png"}
	if targetW != width || targetH != height {
		op.Width, op.Height = targetW, targetH
	}
	out, err := imaging.ProcessContext(ctx, source, op)
	if err != nil {
		return nil, 0, 0, err
	}
	return out, targetW, targetH, nil
}

// fitLongSide scales width x height so the long side is at most limit.
func fitLongSide(width, height, limit int) (int, int) {
	if width <= limit && height <= limit {
		return width, height
	}
	if width >= height {
		return limit, max(1, height*limit/width)
	}
	return max(1, width*limit/height), limit
}

// ReplaceImage stores image bytes produced outside the studio editor
// (an AI edit of a bundle) as a new version of an image asset. The
// bytes are decoded and re-encoded in the asset's own format, so no
// foreign metadata, second payload or other file type survives; the
// original stays in the version history. Save right on the asset, the
// asset must not be locked; hooks and studio events run like an edit.
func (s *AssetService) ReplaceImage(ctx context.Context, access core.UserAccess, userID int64, id int64, data []byte) (core.Asset, error) {
	asset, err := s.Get(ctx, access, id)
	if err != nil {
		return core.Asset{}, err
	}
	if asset == nil {
		return core.Asset{}, core.ErrNotFound
	}
	if asset.Type != core.AssetTypeImage || asset.MimeType == "image/svg+xml" {
		return core.Asset{}, fmt.Errorf("%w: nur Rasterbilder können ersetzt werden", core.ErrConflict)
	}
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightSave); err != nil {
		return core.Asset{}, err
	}
	if asset.Locked {
		return core.Asset{}, fmt.Errorf("%w: Asset ist gesperrt", core.ErrConflict)
	}
	if len(data) == 0 || len(data) > MaxReplaceImageBytes {
		return core.Asset{}, fmt.Errorf("%w: Bild fehlt oder ist zu groß", core.ErrInvalid)
	}
	if !imaging.Supported(data) {
		return core.Asset{}, fmt.Errorf("%w: kein unterstütztes Bildformat", core.ErrInvalid)
	}
	width, height, err := imaging.DecodeDimensions(data)
	if err != nil || width < 1 || height < 1 || width > maxEditImageSide || height > maxEditImageSide {
		return core.Asset{}, fmt.Errorf("%w: ungültige Bildgröße", core.ErrInvalid)
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindAsset, hooks.ActionSave, id, asset.Path, userID); err != nil {
		return core.Asset{}, err
	}
	format, extension := editOutputFormat(asset.MimeType)
	out, err := imaging.ProcessContext(ctx, data, imaging.Operation{Format: format, Quality: 92})
	if err != nil {
		return core.Asset{}, fmt.Errorf("%w: Bild konnte nicht gelesen werden", core.ErrInvalid)
	}
	width32, height32 := int32(width), int32(height)

	// Same pixel size: focus point and crop box still address the same
	// pixels. A new size drops the crop box (the focus is a percentage).
	metadata := asset.Metadata
	if asset.Width == nil || asset.Height == nil || int(*asset.Width) != width || int(*asset.Height) != height {
		metadata = withoutCropBox(asset.Metadata)
	}

	checksum, size, err := s.binary.Save(ctx, bytes.NewReader(out), extension)
	if err != nil {
		return core.Asset{}, err
	}
	storageKey := storageKeyFor(checksum, extension)
	updated, err := s.assets.UpdateFile(ctx, id, checksum, storageKey, size, &width32, &height32)
	if err != nil {
		return core.Asset{}, err
	}
	if string(metadata) != string(asset.Metadata) {
		if withMetadata, err := s.assets.UpdateMetadata(ctx, id, metadata); err == nil {
			updated = withMetadata
		}
	}
	if err := s.versions.InsertAssetVersion(ctx, id, s.nextVersion(ctx, id), "edit", checksum, storageKey, size, &width32, &height32, &userID, metadata); err != nil {
		return core.Asset{}, err
	}
	runHookAfter(s.hooks, ctx, core.ElementKindAsset, hooks.ActionSave, id, updated.Path, userID)
	s.emitEvent(events.Event{Type: events.TypeAssetUploaded, Kind: events.KindAsset, ID: id})
	return updated, nil
}

func withoutCropBox(metadata json.RawMessage) json.RawMessage {
	if len(metadata) == 0 {
		return metadata
	}
	var fields map[string]any
	if err := json.Unmarshal(metadata, &fields); err != nil {
		return metadata
	}
	if _, ok := fields["crop_box"]; !ok {
		return metadata
	}
	delete(fields, "crop_box")
	encoded, err := json.Marshal(fields)
	if err != nil {
		return metadata
	}
	return encoded
}
