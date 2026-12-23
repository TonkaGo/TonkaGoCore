package editables

import (
	"fmt"
	"slices"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func validateSelectorFilters(field core.BrickField) error {
	element := field.Type == "element"
	asset := field.Type == "asset" || field.Type == "assetlist"
	if field.Recursive && field.Type != "asset_folder" {
		return fmt.Errorf("recursive requires an asset folder setting")
	}
	if field.MaxItems < 0 {
		return fmt.Errorf("max_items must be >= 0")
	}
	if field.MaxItems > 0 && field.Type != "assetlist" && field.Type != "relations" {
		return fmt.Errorf("max_items requires a multi-value field")
	}
	if !element && (len(field.Allowed) > 0 || len(field.AllowedDocumentTypes) > 0 || len(field.AllowedObjectTypes) > 0 || len(field.AllowedClasses) > 0) {
		return fmt.Errorf("element filters require an element setting")
	}
	if !element && !asset && len(field.AllowedAssetTypes) > 0 {
		return fmt.Errorf("asset filters require an asset field or element setting")
	}
	types := []struct {
		values []string
		valid  []string
	}{
		{field.Allowed, []string{"asset", "document", "object"}},
		{field.AllowedAssetTypes, []string{"folder", "image", "document", "video", "audio", "other"}},
		{field.AllowedDocumentTypes, []string{"folder", "document", "snippet", "link", "email"}},
		{field.AllowedObjectTypes, []string{"folder", "object"}},
	}
	for _, list := range types {
		for _, value := range list.values {
			if !slices.Contains(list.valid, value) || (asset && value == "folder") {
				return fmt.Errorf("invalid selector type %q", value)
			}
		}
	}
	if field.Display != "" {
		if field.Display != "select" {
			return fmt.Errorf("invalid display %q", field.Display)
		}
		if !element || !slices.Equal(field.Allowed, []string{"object"}) || len(field.AllowedClasses) == 0 {
			return fmt.Errorf("display select requires an element setting with allowed object and allowed_classes")
		}
	}
	for _, class := range field.AllowedClasses {
		if strings.TrimSpace(class) == "" {
			return fmt.Errorf("empty selector class")
		}
	}
	return nil
}
