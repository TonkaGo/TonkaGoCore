package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/tonkago/tonkago/internal/core"
)

type thumbnailState struct {
	Source  string
	Configs map[string]string
}

var thumbnailUpdates [64]sync.Mutex

// PregenerateAssetThumbnails refreshes the base and responsive outputs.
// Source changes invalidate all sizes. A configuration change only
// removes that config's folder, including old signed crops and densities.
func (s *AssetService) PregenerateAssetThumbnails(ctx context.Context, assetID int64, configs []core.ThumbnailConfig) error {
	lock := &thumbnailUpdates[uint64(assetID)%uint64(len(thumbnailUpdates))]
	lock.Lock()
	defer lock.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	asset, err := s.assets.Get(ctx, assetID)
	if err != nil {
		return err
	}
	if asset == nil || asset.Type != core.AssetTypeImage {
		return nil
	}
	state := thumbnailState{Source: asset.Checksum + ":" + thumbnailMetadataState(asset.Metadata), Configs: make(map[string]string, len(configs))}
	for _, config := range configs {
		config.Description = nil
		config.GroupName = nil
		config.ID = 0
		encoded, err := json.Marshal(config)
		if err != nil {
			return fmt.Errorf("encode thumbnail config: %w", err)
		}
		state.Configs[config.Name] = fmt.Sprintf("%x", sha256.Sum256(encoded))
	}
	prefix := fmt.Sprintf("thumbs/%d/", assetID)
	marker := prefix + ".state"
	current, err := s.readMarker(ctx, marker)
	if err != nil {
		return err
	}
	var old thumbnailState
	if current != "" && (json.Unmarshal([]byte(current), &old) != nil || old.Source != state.Source) {
		if err := s.binary.DeletePrefix(ctx, prefix); err != nil {
			return fmt.Errorf("remove stale thumbnails: %w", err)
		}
	} else {
		for name, hash := range old.Configs {
			if state.Configs[name] == hash {
				continue
			}
			// Restrict old configuration names to a single safe path segment.
			if name == "" || name == "." || strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
				continue
			}
			if err := s.binary.DeletePrefix(ctx, prefix+name+"/"); err != nil {
				return fmt.Errorf("remove stale thumbnail config: %w", err)
			}
		}
	}
	// The marker tracks cleanup, not completeness. A failed encoder must not
	// cause successful configurations to be purged again on the next job.
	encoded, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if string(encoded) != current {
		if err := s.binary.SaveKey(ctx, marker, strings.NewReader(string(encoded))); err != nil {
			return fmt.Errorf("write thumbnail state: %w", err)
		}
	}
	var failed []string
	for _, config := range configs {
		for variant := -1; variant < len(config.Responsive); variant++ {
			_, _, reader, err := s.renderThumbnail(ctx, asset, config, variant, 0, nil)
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
		// No usable marker. Each rendition still verifies its own cache key.
		return "", nil
	}
	defer func() { _ = reader.Close() }()
	data, err := io.ReadAll(reader)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
