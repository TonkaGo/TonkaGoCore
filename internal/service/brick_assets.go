package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func (s *DocumentService) validateBrickAssetField(ctx context.Context, access core.UserAccess, field core.BrickField, raw json.RawMessage) error {
	var value any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return fmt.Errorf("%w: ungültiges Assetfeld %s", core.ErrInvalid, field.Name)
	}
	var values []any
	if field.Type == "assetlist" {
		switch typed := value.(type) {
		case []any:
			values = typed
		case string:
			for _, id := range strings.Split(typed, ",") {
				if strings.TrimSpace(id) != "" {
					values = append(values, id)
				}
			}
		default:
			return fmt.Errorf("%w: ungültige Assetliste %s", core.ErrInvalid, field.Name)
		}
		if field.MaxItems > 0 && len(values) > field.MaxItems {
			return fmt.Errorf("%w: Assetliste %s überschreitet das Maximum von %d Einträgen", core.ErrInvalid, field.Name, field.MaxItems)
		}
	} else {
		if object, ok := value.(map[string]any); ok {
			value = object["asset_id"]
		}
		values = []any{value}
	}
	for _, entry := range values {
		if entry == nil || entry == "" {
			continue
		}
		var rawID string
		switch typed := entry.(type) {
		case string:
			rawID = strings.TrimSpace(typed)
		case json.Number:
			rawID = string(typed)
		default:
			return fmt.Errorf("%w: ungültiges Asset in %s", core.ErrInvalid, field.Name)
		}
		id, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil || id < 1 {
			return fmt.Errorf("%w: ungültiges Asset in %s", core.ErrInvalid, field.Name)
		}
		if s.brickAssets == nil {
			return fmt.Errorf("brick asset lookup unavailable")
		}
		asset, err := s.brickAssets.Get(ctx, access, id)
		if err != nil {
			return fmt.Errorf("load brick asset %d: %w", id, err)
		}
		if asset == nil {
			// Deleted asset: degrade like flat image editables
			// (placeholder/hint in the studio, nothing publicly)
			// instead of blocking every save of the document.
			continue
		}
		if asset.Type == core.AssetTypeFolder || (len(field.AllowedAssetTypes) > 0 && !slices.Contains(field.AllowedAssetTypes, asset.Type)) {
			return fmt.Errorf("%w: Asset %d in %s ist nicht erlaubt", core.ErrInvalid, id, field.Name)
		}
	}
	return nil
}
