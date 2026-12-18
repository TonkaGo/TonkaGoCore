package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/imaging"
)

// maxImportImageSide caps the long side of an imported image.
const maxImportImageSide = 4096

// ImageImport mirrors bundle.ImageImport.
type ImageImport struct {
	Folder    string
	Filename  string
	Data      []byte
	Language  string
	Alt       string
	Title     string
	Copyright string
	SourceURL string
}

// ImportImage creates an image asset from bytes a bundle fetched outside.
// The bytes are decoded and re-encoded like in ReplaceImage; alt text,
// title, copyright and source become the first metadata.
func (s *AssetService) ImportImage(ctx context.Context, access core.UserAccess, userID int64, image ImageImport) (core.Asset, error) {
	if !access.HasPermission(PermissionAssetsUpload) {
		return core.Asset{}, core.ErrForbidden
	}
	if len(image.Data) == 0 || len(image.Data) > MaxReplaceImageBytes {
		return core.Asset{}, fmt.Errorf("%w: Bild fehlt oder ist zu groß", core.ErrInvalid)
	}
	if !imaging.Supported(image.Data) {
		return core.Asset{}, fmt.Errorf("%w: kein unterstütztes Bildformat", core.ErrInvalid)
	}
	width, height, err := imaging.DecodeDimensions(image.Data)
	if err != nil || width < 1 || height < 1 || width > maxEditImageSide || height > maxEditImageSide {
		return core.Asset{}, fmt.Errorf("%w: ungültige Bildgröße", core.ErrInvalid)
	}
	orientation := imageOrientation(ctx, image.Data)
	if orientation >= 5 {
		width, height = height, width
	}
	format, extension := editOutputFormat(http.DetectContentType(image.Data))
	op := imaging.Operation{Orientation: orientation, Format: format, Quality: 90}
	if w, h := fitLongSide(width, height, maxImportImageSide); w != width || h != height {
		op.Width, op.Height = w, h
	}
	if extension == "jpeg" {
		extension = "jpg"
	}
	base := strings.TrimSpace(image.Filename)
	if ext := filenameExtension(base); ext != "" {
		base = strings.TrimSuffix(base, "."+ext)
	}
	filename := base + "." + extension
	if err := validateFilename(filename); err != nil {
		return core.Asset{}, err
	}
	folder, err := s.ensureFolderPath(ctx, access, userID, image.Folder)
	if err != nil {
		return core.Asset{}, err
	}
	path, _, err := s.buildPath(ctx, &folder.ID, filename)
	if err != nil {
		return core.Asset{}, err
	}
	if err := requireRight(access, core.ElementAsset, parentPathOfAsset(&folder.ID, path), core.RightCreate); err != nil {
		return core.Asset{}, err
	}
	existing, err := s.assets.GetByPath(ctx, path)
	if err != nil {
		return core.Asset{}, err
	}
	if existing != nil {
		var stored struct {
			SourceURL string `json:"source_url"`
		}
		_ = json.Unmarshal(existing.Metadata, &stored)
		if image.SourceURL != "" && stored.SourceURL == image.SourceURL && existing.Type == core.AssetTypeImage {
			if err := requireRight(access, core.ElementAsset, existing.Path, core.RightView); err == nil {
				return *existing, nil
			}
		}
		if filename, path, err = s.freeFilename(ctx, &folder.ID, filename); err != nil {
			return core.Asset{}, err
		}
	}
	out, err := imaging.ProcessContext(ctx, image.Data, op)
	if err != nil {
		return core.Asset{}, fmt.Errorf("%w: Bild konnte nicht gelesen werden", core.ErrInvalid)
	}
	metadata, err := json.Marshal(importMetadata(image))
	if err != nil {
		return core.Asset{}, err
	}
	return s.storeUploadWith(ctx, &folder.ID, path, filename, bytes.NewReader(out), metadata, &userID, userID)
}

func importMetadata(image ImageImport) map[string]any {
	metadata := map[string]any{}
	if text := strings.TrimSpace(image.Alt); text != "" {
		metadata["alt"] = map[string]string{image.Language: text}
	}
	if text := strings.TrimSpace(image.Title); text != "" {
		metadata["title"] = map[string]string{image.Language: text}
	}
	if text := strings.TrimSpace(image.Copyright); text != "" {
		metadata["copyright"] = text
	}
	if strings.HasPrefix(image.SourceURL, "https://") || strings.HasPrefix(image.SourceURL, "http://") {
		metadata["source_url"] = image.SourceURL
	}
	return metadata
}

// ensureFolderPath resolves an absolute asset folder path and creates
// missing levels with the rights of the user.
func (s *AssetService) ensureFolderPath(ctx context.Context, access core.UserAccess, userID int64, folderPath string) (core.Asset, error) {
	trimmed := strings.Trim(strings.TrimSpace(folderPath), "/")
	if !strings.HasPrefix(strings.TrimSpace(folderPath), "/") || trimmed == "" {
		return core.Asset{}, fmt.Errorf("%w: asset folder path must be absolute", core.ErrInvalid)
	}
	var parentID *int64
	var current core.Asset
	for _, segment := range strings.Split(trimmed, "/") {
		path, _, err := s.buildPath(ctx, parentID, segment)
		if err != nil {
			return core.Asset{}, err
		}
		existing, err := s.assets.GetByPath(ctx, path)
		if err != nil {
			return core.Asset{}, err
		}
		if existing == nil {
			created, err := s.CreateFolder(ctx, access, userID, parentID, segment)
			if errors.Is(err, core.ErrConflict) { // created in the meantime
				existing, err = s.assets.GetByPath(ctx, path)
				if err == nil && existing == nil {
					err = core.ErrNotFound
				}
			} else if err == nil {
				existing = &created
			}
			if err != nil {
				return core.Asset{}, err
			}
		}
		if existing.Type != core.AssetTypeFolder {
			return core.Asset{}, fmt.Errorf("%w: %q exists and is not a folder", core.ErrConflict, path)
		}
		current = *existing
		id := current.ID
		parentID = &id
	}
	return current, nil
}
