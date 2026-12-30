package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/site"
)

type pageAssets struct {
	assets       *AssetService
	dependencies *DependenciesService
	language     string
}

// NewPageAssets lets a controller manage files with the system identity
// (same content checks as studio uploads).
func NewPageAssets(assets *AssetService, dependencies *DependenciesService, language string) site.Assets {
	if assets == nil {
		return nil
	}
	return pageAssets{assets: assets, dependencies: dependencies, language: language}
}

func (p pageAssets) ByPath(ctx context.Context, path string) (*site.Asset, error) {
	asset, err := p.assets.assets.GetByPath(ctx, path)
	if err != nil || asset == nil {
		return nil, err
	}
	metadata, err := assetMetadata(asset)
	if err != nil {
		return nil, err
	}
	return &site.Asset{ID: asset.ID, Path: asset.Path, MimeType: asset.MimeType, Metadata: metadata}, nil
}

func (p pageAssets) Create(ctx context.Context, path string, content []byte, options ...site.CreateOption) (site.CreatedAsset, error) {
	folderPath, filename, collected, err := splitCreatePath(path, options)
	if err != nil {
		return site.CreatedAsset{}, err
	}
	if collected.Published {
		return site.CreatedAsset{}, errors.New("create: files cannot be published, a published page shows them")
	}
	var folderID *int64
	if folderPath != "/" {
		folder, err := p.assets.ensureSystemFolderPath(ctx, folderPath)
		if err != nil {
			return site.CreatedAsset{}, fmt.Errorf("create asset: %w", err)
		}
		folderID = &folder.ID
	}
	created, err := pageCreate[core.Asset, site.CreatedAsset]{
		find: func(filename string) (*core.Asset, error) {
			return p.assets.assets.GetByPath(ctx, joinDocumentPath(folderPath, filename))
		},
		unique: func() (string, error) { return p.assets.uniqueAssetFilename(ctx, folderID, filename) },
		create: func(filename string) (site.CreatedAsset, error) {
			asset, err := p.assets.CreateSystemAsset(ctx, folderID, filename, bytes.NewReader(content))
			return site.CreatedAsset{ID: asset.ID, Path: asset.Path, MimeType: asset.MimeType}, err
		},
		update: func(existing *core.Asset) (site.CreatedAsset, error) {
			return site.CreatedAsset{ID: existing.ID, Path: existing.Path, MimeType: existing.MimeType, Updated: true}, p.Replace(ctx, existing.ID, content)
		},
	}.run(folderPath, filename, collected)
	if err != nil {
		return site.CreatedAsset{}, fmt.Errorf("create asset: %w", err)
	}
	return created, nil
}

func (p pageAssets) Update(ctx context.Context, id int64, metadata map[string]any) error {
	asset, err := p.get(ctx, id)
	if err != nil {
		return fmt.Errorf("update asset %d: %w", id, err)
	}
	merged, err := assetMetadata(asset)
	if err != nil {
		return err
	}
	for field, value := range metadata {
		text, isText := value.(string)
		switch {
		case value == nil:
			delete(merged, field)
		case isText && (field == "title" || field == "alt") && p.language != "":
			languages, _ := merged[field].(map[string]any)
			if languages == nil {
				languages = map[string]any{}
			}
			languages[p.language] = text
			merged[field] = languages
		default:
			merged[field] = value
		}
	}
	raw, err := json.Marshal(merged)
	if err != nil {
		return fmt.Errorf("update asset %d: %w", id, err)
	}
	if _, err := p.assets.UpdateMetadata(ctx, core.UserAccess{IsAdmin: true}, 0, id, raw); err != nil {
		return fmt.Errorf("update asset %d: %w", id, err)
	}
	return nil
}

func (p pageAssets) Replace(ctx context.Context, id int64, content []byte) error {
	asset, err := p.get(ctx, id)
	if err == nil {
		_, err = p.assets.ReplaceFile(ctx, core.UserAccess{IsAdmin: true}, 0, id, asset.Filename, io.NopCloser(bytes.NewReader(content)))
	}
	if err != nil {
		return fmt.Errorf("replace asset %d: %w", id, err)
	}
	return nil
}

func (p pageAssets) Delete(ctx context.Context, id int64) error {
	asset, err := p.get(ctx, id)
	if err != nil {
		return fmt.Errorf("delete asset %d: %w", id, err)
	}
	children, err := p.assets.assets.CountChildren(ctx, id)
	if err != nil {
		return fmt.Errorf("delete asset %d: %w", id, err)
	}
	if children > 0 {
		return fmt.Errorf("delete asset %d: the folder %s is not empty", id, asset.Path)
	}
	if err := guardSystemDeletion(ctx, p.dependencies, core.ElementKindAsset, id, asset.Path, func() error {
		return p.assets.Delete(ctx, core.UserAccess{IsAdmin: true}, id)
	}); err != nil {
		return fmt.Errorf("delete asset %d: %w", id, err)
	}
	return nil
}

func (p pageAssets) get(ctx context.Context, id int64) (*core.Asset, error) {
	asset, err := p.assets.assets.Get(ctx, id)
	if err == nil && asset == nil {
		err = core.ErrNotFound
	}
	return asset, err
}

func assetMetadata(asset *core.Asset) (map[string]any, error) {
	metadata := map[string]any{}
	if len(asset.Metadata) > 0 {
		if err := json.Unmarshal(asset.Metadata, &metadata); err != nil {
			return nil, fmt.Errorf("decode metadata of asset %d: %w", asset.ID, err)
		}
	}
	if metadata == nil { // stored null
		metadata = map[string]any{}
	}
	return metadata, nil
}
