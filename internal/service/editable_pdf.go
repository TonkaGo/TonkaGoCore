package service

import (
	"context"
	"fmt"
	"strconv"

	"github.com/tonkago/tonkago/internal/core"
)

func (s *DocumentService) validatePDFEditables(ctx context.Context, access core.UserAccess, editables []core.DocumentEditable) error {
	for _, editable := range editables {
		if editable.Type != core.EditableTypePDF {
			continue
		}
		id, err := core.PDFEditableAssetID(editable.Data)
		if err != nil {
			return fmt.Errorf("%w: PDF %q: %v", core.ErrInvalid, editable.Name, err)
		}
		if id == "" {
			continue
		}
		if s.brickAssets == nil {
			return fmt.Errorf("PDF asset lookup unavailable")
		}
		assetID, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return fmt.Errorf("parse PDF asset ID: %w", err)
		}
		asset, err := s.brickAssets.Get(ctx, access, assetID)
		if err != nil {
			return fmt.Errorf("load PDF asset: %w", err)
		}
		if asset == nil || asset.Type != core.AssetTypeDocument || asset.MimeType != "application/pdf" {
			return fmt.Errorf("%w: PDF %q benötigt ein vorhandenes PDF-Asset", core.ErrInvalid, editable.Name)
		}
	}
	return nil
}
