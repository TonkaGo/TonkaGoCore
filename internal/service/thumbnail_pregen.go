package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
)

// PregenerateAssetThumbnails renders every thumbnail of an image asset
// ahead of time: the base size and each responsive variant of every
// config, under thumbs/<asset>/. Pages then read the files from storage
// instead of rendering on their first request.
//
// The renditions belong to one state: the asset checksum, its focus
// point / crop box (thumbnailMetadataState) and the set of thumbnail
// configs. A marker thumbs/<asset>/.state holds that state's
// hash; when it changed, the old renditions are removed first, so a
// changed image or config never leaves stale files behind.
func (s *AssetService) PregenerateAssetThumbnails(ctx context.Context, assetID int64, configs []core.ThumbnailConfig) error {
	asset, err := s.assets.Get(ctx, assetID)
	if err != nil {
		return err
	}
	if asset == nil || asset.Type != core.AssetTypeImage {
		return nil
	}
	configJSON, err := json.Marshal(configs)
	if err != nil {
		return fmt.Errorf("encode thumbnail configs: %w", err)
	}
	stateHash := fmt.Sprintf("%x", sha256.Sum256([]byte(asset.Checksum+"\n"+thumbnailMetadataState(asset.Metadata)+"\n"+string(configJSON))))
	marker := fmt.Sprintf("thumbs/%d/.state", assetID)
	if current, err := s.readMarker(ctx, marker); err != nil {
		return err
	} else if current != stateHash {
		if err := s.binary.DeletePrefix(ctx, fmt.Sprintf("thumbs/%d/", assetID)); err != nil {
			return fmt.Errorf("remove stale thumbnails: %w", err)
		}
		if err := s.binary.SaveKey(ctx, marker, strings.NewReader(stateHash)); err != nil {
			return fmt.Errorf("write thumbnail state: %w", err)
		}
	}
	access := core.UserAccess{IsAdmin: true}
	var failed []string
	for _, config := range configs {
		for variant := -1; variant < len(config.Responsive); variant++ {
			_, _, reader, err := s.ThumbnailVariant(ctx, access, assetID, config, variant)
			if err != nil {
				failed = append(failed, fmt.Sprintf("%s[%d]: %v", config.Name, variant, err))
				continue
			}
			_ = reader.Close()
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("pregenerate thumbnails of asset %d: %s", assetID, strings.Join(failed, "; "))
	}
	return nil
}

// AllAssetIDs lists every asset id; PregenerateAssetThumbnails skips the
// ones that are not images.
func (s *AssetService) AllAssetIDs(ctx context.Context) ([]int64, error) {
	return s.assets.AllAssetIDs(ctx)
}

// readMarker returns the stored state hash, empty when there is none.
func (s *AssetService) readMarker(ctx context.Context, key string) (string, error) {
	reader, err := s.binary.Open(ctx, key)
	if err != nil {
		// No marker yet: the renditions are treated as stale.
		return "", nil
	}
	defer func() { _ = reader.Close() }()
	data, err := io.ReadAll(reader)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
