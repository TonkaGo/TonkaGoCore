package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
)

func (s *DocumentService) validateBrickSettings(ctx context.Context, access core.UserAccess, editables []core.DocumentEditable) error {
	if s.bricks == nil {
		return nil
	}
	for _, editable := range editables {
		if !strings.HasPrefix(editable.Name, "areas:") {
			continue
		}
		var area struct {
			Bricks []struct {
				Type string                     `json:"type"`
				Data map[string]json.RawMessage `json:"data"`
			} `json:"bricks"`
		}
		if err := json.Unmarshal(normalizeEditableData(editable.Data), &area); err != nil {
			return fmt.Errorf("%w: ungültiger Blockbereich %s", core.ErrInvalid, editable.Name)
		}
		for _, brick := range area.Bricks {
			definition, ok := s.bricks.Type(brick.Type)
			if !ok {
				continue
			}
			for _, field := range definition.Fields {
				if field.Type != "asset" && field.Type != "assetlist" {
					continue
				}
				raw, exists := brick.Data[field.Name]
				if !exists || string(raw) == "null" {
					continue
				}
				if err := s.validateBrickAssetField(ctx, access, field, raw); err != nil {
					return err
				}
			}
			for _, setting := range definition.Settings {
				raw, exists := brick.Data[setting.Name]
				if !exists || string(raw) == "null" {
					continue
				}
				if setting.Type == "element" {
					if err := s.validateBrickElementSetting(ctx, access, setting, raw); err != nil {
						return err
					}
					continue
				}

				var value string
				if err := json.Unmarshal(raw, &value); err != nil {
					return fmt.Errorf("%w: ungültige Block-Einstellung %s", core.ErrInvalid, setting.Name)
				}
				if value == "" {
					continue
				}
				switch setting.Type {
				case "select":
					valid := false
					for _, option := range setting.Options {
						if option.Value == value {
							valid = true
							break
						}
					}
					if !valid {
						return fmt.Errorf("%w: ungültige Auswahl für %s", core.ErrInvalid, setting.Name)
					}
				case "asset_folder":
					id, err := strconv.ParseInt(value, 10, 64)
					if err != nil || id < 1 {
						return fmt.Errorf("%w: ungültiger Asset-Ordner für %s", core.ErrInvalid, setting.Name)
					}
					if s.brickAssets == nil {
						return fmt.Errorf("brick asset lookup unavailable")
					}
					asset, err := s.brickAssets.Get(ctx, access, id)
					if err != nil {
						return fmt.Errorf("load brick asset folder: %w", err)
					}
					if asset == nil || asset.Type != core.AssetTypeFolder {
						return fmt.Errorf("%w: Asset-Ordner für %s nicht gefunden", core.ErrInvalid, setting.Name)
					}
					if err := requireRight(access, core.ElementAsset, asset.Path, core.RightList); err != nil {
						return err
					}
					if err := s.validateBrickFolderContents(ctx, access, id, setting.Recursive); err != nil {
						return err
					}
				case "thumbnail":
					if s.brickThumbnails == nil {
						return fmt.Errorf("brick thumbnail lookup unavailable")
					}

					config, err := s.brickThumbnails.GetByName(ctx, value)
					if err != nil {
						return fmt.Errorf("load brick thumbnail: %w", err)
					}
					if config == nil {
						return fmt.Errorf("%w: Thumbnail-Konfiguration für %s nicht gefunden", core.ErrInvalid, setting.Name)
					}
				}
			}
		}
	}
	return nil
}

func (s *DocumentService) validateBrickFolderContents(ctx context.Context, access core.UserAccess, folderID int64, recursive bool) error {
	pending := []int64{folderID}
	seen := map[int64]bool{folderID: true}
	for len(pending) > 0 {
		id := pending[0]
		pending = pending[1:]
		children, err := s.brickAssets.ListChildren(ctx, access, id)
		if err != nil {
			return fmt.Errorf("list brick asset folder: %w", err)
		}
		for _, child := range children {
			if child.Type == core.AssetTypeImage && !access.Allows(core.ElementAsset, child.Path, core.RightView) {
				return core.ErrForbidden
			}
			if recursive && child.Type == core.AssetTypeFolder {
				if !access.Allows(core.ElementAsset, child.Path, core.RightView) || !access.Allows(core.ElementAsset, child.Path, core.RightList) {
					return core.ErrForbidden
				}
				if seen[child.ID] {
					return fmt.Errorf("cycle in brick asset folders at %d", child.ID)
				}
				seen[child.ID] = true
				pending = append(pending, child.ID)
			}
		}
	}
	return nil
}
