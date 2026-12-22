package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

type thumbnailState struct {
	Source  string
	Configs map[string]string
}

// thumbnailRenderConfig excludes delivery-only flags from both the state
// marker and file key. Never mutate the shared responsive options.
func thumbnailRenderConfig(config core.ThumbnailConfig) core.ThumbnailConfig {
	config.Downloadable = false
	// A responsive copy of an empty transformation list can be nil.
	// Use the same JSON representation as an empty database list.
	if config.Transformations == nil {
		config.Transformations = []core.ThumbnailTransform{}
	}
	if config.Responsive == nil {
		config.Responsive = []core.ThumbnailResponsiveVariant{}
	}
	copied := false
	for i, v := range config.Responsive {
		if v.Options == nil || v.Options.Downloadable == nil {
			continue
		}
		if !copied {
			config.Responsive = append([]core.ThumbnailResponsiveVariant(nil), config.Responsive...)
			copied = true
		}
		options := *v.Options
		options.Downloadable = nil
		if options == (core.ThumbnailResponsiveOptions{}) {
			config.Responsive[i].Options = nil
		} else {
			config.Responsive[i].Options = &options
		}
	}
	return config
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
		config = thumbnailRenderConfig(config)
		config.Description = nil
		config.GroupName = nil
		config.ID = 0
		encoded, err := json.Marshal(config)
		if err != nil {
			return fmt.Errorf("encode thumbnail config: %w", err)
		}
		// Refresh pre-normalization directories once, including obsolete keys.
		state.Configs[config.Name] = fmt.Sprintf("v2:%x", sha256.Sum256(encoded))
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

// AssetIDsByType selects background job candidates. Jobs still check the current asset before rendering.
func (s *AssetService) AssetIDsByType(ctx context.Context, kind string) ([]int64, error) {
	return s.assets.AssetIDsByType(ctx, kind)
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
