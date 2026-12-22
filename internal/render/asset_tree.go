package render

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/editables"
)

// TemplateAsset is the safe, template-facing subset of an asset.
type TemplateAsset struct {
	ID       int64
	Filename string
	Path     string
	Type     string
	Alt      string
	Title    string
	// Description is the localized SEO description, Copyright the
	// credit line (one text for all languages).
	Description string
	Copyright   string
}

func (a TemplateAsset) IsImage() bool { return a.Type == core.AssetTypeImage }

func (v *DocumentView) SetAssetFolderAssets(lookup func(context.Context, int64, bool, string) ([]core.Asset, error)) {
	v.assetFolderAssets = lookup
}

func (v *DocumentView) templateAsset(asset core.Asset) (TemplateAsset, error) {
	result := TemplateAsset{ID: asset.ID, Filename: asset.Filename, Path: asset.Path, Type: asset.Type}
	if asset.Type == core.AssetTypeImage {
		if v.assetCache == nil {
			v.assetCache = make(map[int64]*core.Asset)
		}
		v.assetCache[asset.ID] = &asset
		texts, _, err := v.assetTexts(strconv.FormatInt(asset.ID, 10))
		if err != nil {
			return TemplateAsset{}, err
		}
		result.Alt, result.Title = texts.Alt, texts.Title
		result.Description, result.Copyright = texts.Description, texts.Copyright
	}
	return result, nil
}

func (v *DocumentView) assetOriginalURL(value any) (string, error) {
	if value == nil || strings.TrimSpace(optionText(value)) == "" {
		return "", nil
	}
	asset, err := v.assetByID(value)
	if err != nil || asset == nil || asset.Type == core.AssetTypeFolder {
		return "", err
	}
	return v.assetFor(strconv.FormatInt(asset.ID, 10), AssetContentURL), nil
}

func assetTreeID(value any) (int64, error) {
	text := strings.TrimSpace(optionText(value))
	id, err := strconv.ParseInt(text, 10, 64)
	if err != nil || id < 1 {
		return 0, fmt.Errorf("invalid asset ID %q", text)
	}
	return id, nil
}

func (v *DocumentView) folderAssets(folder any, recursive bool, types []string) ([]TemplateAsset, error) {
	if len(types) > 1 {
		return nil, fmt.Errorf("at most one asset type may be specified")
	}
	id, err := assetTreeID(folder)
	if err != nil {
		return nil, err
	}
	if v.assetFolderAssets == nil {
		return nil, fmt.Errorf("asset folder lookup unavailable")
	}
	kind := ""
	if len(types) == 1 {
		kind = types[0]
	}
	assets, err := v.assetFolderAssets(v.ctx, id, recursive, kind)
	if err != nil {
		return nil, fmt.Errorf("list assets in folder %d: %w", id, err)
	}
	// Templates enumerate folders for galleries/listings; cap the
	// result so one page render cannot materialize a whole library.
	if len(assets) > 1000 {
		assets = assets[:1000]
	}
	result := make([]TemplateAsset, 0, len(assets))
	for _, asset := range assets {
		item, err := v.templateAsset(asset)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}

// AssetChildren lists the direct children of an asset folder.
func (v *DocumentView) assetChildren(folder any, types ...string) ([]TemplateAsset, error) {
	return v.folderAssets(folder, false, types)
}

// AssetDescendants lists all descendants of an asset folder.
func (v *DocumentView) assetDescendants(folder any, types ...string) ([]TemplateAsset, error) {
	return v.folderAssets(folder, true, types)
}

// Assets resolves the IDs in a stored asset list.
func (v *DocumentView) assets(value any) ([]TemplateAsset, error) {
	switch typed := value.(type) {
	case nil, string, []string:
	case []any:
		for _, item := range typed {
			switch item.(type) {
			case string, float64, json.Number:
				if strings.TrimSpace(optionText(item)) != "" {
					if _, err := assetTreeID(item); err != nil {
						return nil, err
					}
				}
			default:
				return nil, fmt.Errorf("invalid asset list item of type %T", item)
			}
		}
	default:
		return nil, fmt.Errorf("invalid asset list of type %T", value)
	}
	ids := editables.AssetIDs(value)
	if len(ids) > 1000 {
		ids = ids[:1000]
	}
	result := make([]TemplateAsset, 0, len(ids))
	for _, raw := range ids {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		id, err := assetTreeID(raw)
		if err != nil {
			return nil, err
		}
		if v.assetLookup == nil {
			return nil, fmt.Errorf("asset lookup unavailable")
		}
		asset, err := v.assetLookup(v.ctx, id)
		if err != nil {
			if errors.Is(err, core.ErrNotFound) {
				// Stale list entry (asset deleted): skip it instead
				// of failing the whole page render.
				continue
			}
			return nil, fmt.Errorf("load asset %d: %w", id, err)
		}
		if asset == nil {
			continue
		}
		item, err := v.templateAsset(*asset)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}

func (b *BrickDocumentView) assetChildren(folder any, types ...string) ([]TemplateAsset, error) {
	return b.view.assetChildren(folder, types...)
}

func (b *BrickDocumentView) assetDescendants(folder any, types ...string) ([]TemplateAsset, error) {
	return b.view.assetDescendants(folder, types...)
}

func (b *BrickDocumentView) assets(value any) ([]TemplateAsset, error) {
	return b.view.assets(value)
}

func (b *BrickDocumentView) thumbnail(assetID any, name string) (Thumbnail, error) {
	return b.view.thumbnail(assetID, name)
}
