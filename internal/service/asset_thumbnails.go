package service

// Thumbnail rendering and image editing for the asset service
// (ARCHITECTURE.md §8, Phase 3): thumbnails are rendered on demand with
// the focus point from the metadata and cached in the storage; image
// edits create a new version (the original stays in the history).

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/imaging"
)

// Thumbnail renders one thumbnail config for an asset (images only) and
// caches the result in the storage under thumbs/<asset>/<config>. The
// focus point from the metadata steers the crop (mode focus).
func (s *AssetService) Thumbnail(ctx context.Context, access core.UserAccess, id int64, config core.ThumbnailConfig) (string, string, io.ReadCloser, error) {
	asset, err := s.Get(ctx, access, id)
	if err != nil {
		return "", "", nil, err
	}
	if asset == nil {
		return "", "", nil, core.ErrNotFound
	}
	if asset.Type != core.AssetTypeImage {
		return "", "", nil, fmt.Errorf("%w: nur Bilder haben Thumbnails", core.ErrConflict)
	}

	// ReferenceCMS-style auto format: webp when the encoder is available,
	// jpeg otherwise; the cache key carries the resolved extension.
	format := config.Format
	if format == core.ThumbnailFormatAuto {
		if imaging.WebpAvailable() {
			format = core.ThumbnailFormatWebp
		} else {
			format = core.ThumbnailFormatJpeg
		}
	}
	cacheKey := "thumbs/" + fmt.Sprint(asset.ID) + "/" + config.Name + "/" + asset.Checksum + "." + format
	if reader, err := s.binary.Open(ctx, cacheKey); err == nil {
		return cacheKey, thumbnailMime(format), reader, nil
	}

	reader, err := s.binary.Open(ctx, asset.StorageKey)
	if err != nil {
		return "", "", nil, err
	}
	source, err := io.ReadAll(reader)
	if err != nil {
		_ = reader.Close()
		return "", "", nil, err
	}
	_ = reader.Close()

	focusX, focusY := focusFromMetadata(asset.Metadata)
	out, err := imaging.Process(source, imaging.Operation{
		// High resolution multiplies the target size (retina 2x …).
		Width:   int(float64(config.Width) * config.HighResolution),
		Height:  int(float64(config.Height) * config.HighResolution),
		FocusX:  focusX,
		FocusY:  focusY,
		Format:  format,
		Quality: config.Quality,
	})
	if err != nil {
		return "", "", nil, err
	}
	if err := s.binary.SaveKey(ctx, cacheKey, bytes.NewReader(out)); err != nil {
		return "", "", nil, err
	}
	outReader, err := s.binary.Open(ctx, cacheKey)
	if err != nil {
		return "", "", nil, err
	}
	return cacheKey, thumbnailMime(format), outReader, nil
}

// thumbnailMime maps the resolved format to its content type.
func thumbnailMime(format string) string {
	switch format {
	case core.ThumbnailFormatPng:
		return "image/png"
	case core.ThumbnailFormatWebp:
		return "image/webp"
	default:
		return "image/jpeg"
	}
}

// EditImage applies a crop/scale operation to an image and stores the
// result as a new asset version (the original stays in the history).
func (s *AssetService) EditImage(ctx context.Context, access core.UserAccess, userID int64, id int64, op core.ImageEditOperation) (core.Asset, error) {
	asset, err := s.Get(ctx, access, id)
	if err != nil {
		return core.Asset{}, err
	}
	if asset == nil {
		return core.Asset{}, core.ErrNotFound
	}
	if asset.Type != core.AssetTypeImage {
		return core.Asset{}, fmt.Errorf("%w: nur Bilder können bearbeitet werden", core.ErrConflict)
	}
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightSave); err != nil {
		return core.Asset{}, err
	}
	if asset.Locked {
		return core.Asset{}, fmt.Errorf("%w: Asset ist gesperrt", core.ErrConflict)
	}

	reader, err := s.binary.Open(ctx, asset.StorageKey)
	if err != nil {
		return core.Asset{}, err
	}
	source, err := io.ReadAll(reader)
	if err != nil {
		_ = reader.Close()
		return core.Asset{}, err
	}
	_ = reader.Close()

	out, err := imaging.Process(source, imaging.Operation{
		CropX:   op.CropX,
		CropY:   op.CropY,
		CropW:   op.CropW,
		CropH:   op.CropH,
		Width:   op.Width,
		Height:  op.Height,
		FocusX:  op.FocusX,
		FocusY:  op.FocusY,
		Format:  "png",
		Quality: 90,
	})
	if err != nil {
		return core.Asset{}, err
	}
	var width32, height32 int32
	if op.Width == 0 || op.Height == 0 {
		decodedWidth, decodedHeight, err := imaging.DecodeDimensions(out)
		if err != nil {
			return core.Asset{}, err
		}
		width32 = int32(decodedWidth)
		height32 = int32(decodedHeight)
	} else {
		width32 = int32(op.Width)
		height32 = int32(op.Height)
	}

	checksum, size, err := s.binary.Save(ctx, bytes.NewReader(out), "png")
	if err != nil {
		return core.Asset{}, err
	}
	storageKey := storageKeyFor(checksum, "png")
	updated, err := s.assets.UpdateFile(ctx, id, checksum, storageKey, size, &width32, &height32)
	if err != nil {
		return core.Asset{}, err
	}
	if err := s.versions.InsertAssetVersion(ctx, id, s.nextVersion(ctx, id), "edit", checksum, storageKey, size, &width32, &height32, &userID, asset.Metadata); err != nil {
		return core.Asset{}, err
	}
	return updated, nil
}

// ThumbnailPublic renders a thumbnail for the public delivery. Assets
// have no publish workflow (v1) — thumbnails are public, the full
// content stays behind the session.
func (s *AssetService) ThumbnailPublic(ctx context.Context, id int64, config core.ThumbnailConfig) (string, io.ReadCloser, error) {
	asset, err := s.assets.Get(ctx, id)
	if err != nil {
		return "", nil, err
	}
	if asset == nil || asset.Type != core.AssetTypeImage {
		return "", nil, core.ErrNotFound
	}
	_, mimeType, reader, err := s.Thumbnail(ctx, core.UserAccess{IsAdmin: true}, id, config)
	if err != nil {
		return "", nil, err
	}
	return mimeType, reader, nil
}

// focusFromMetadata reads the focus point (percent) from the metadata.
func focusFromMetadata(metadata json.RawMessage) (float64, float64) {
	if len(metadata) == 0 {
		return 50, 50
	}
	var parsed struct {
		FocusX float64 `json:"focus_x"`
		FocusY float64 `json:"focus_y"`
	}
	if err := json.Unmarshal(metadata, &parsed); err != nil {
		return 50, 50
	}
	return parsed.FocusX, parsed.FocusY
}
