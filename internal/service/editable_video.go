package service

import (
	"context"
	"fmt"
	"mime"
	"strconv"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
)

func (s *DocumentService) validateVideoEditables(ctx context.Context, access core.UserAccess, editables []core.DocumentEditable) error {
	for _, editable := range editables {
		if editable.Type != core.EditableTypeVideo {
			continue
		}
		id, err := core.VideoEditableAssetID(editable.Data)
		if err != nil {
			return fmt.Errorf("%w: video %q: %v", core.ErrInvalid, editable.Name, err)
		}
		if id == "" {
			continue
		}
		if s.brickAssets == nil {
			return fmt.Errorf("video asset lookup unavailable")
		}
		assetID, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return fmt.Errorf("parse video asset ID: %w", err)
		}
		asset, err := s.brickAssets.Get(ctx, access, assetID)
		if err != nil {
			return fmt.Errorf("load video asset: %w", err)
		}
		if asset == nil || asset.Type != core.AssetTypeVideo || !isVideoMIME(asset.MimeType) {
			return fmt.Errorf("%w: video %q benötigt ein vorhandenes Video-Asset mit video/*-MIME", core.ErrInvalid, editable.Name)
		}
	}
	return nil
}

func isVideoMIME(mimeType string) bool {
	mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(mimeType))
	mediaType = strings.ToLower(mediaType)
	return err == nil && strings.HasPrefix(mediaType, "video/") && len(mediaType) > len("video/")
}
