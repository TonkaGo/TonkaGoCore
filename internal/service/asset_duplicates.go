package service

import (
	"context"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

const maxShownDuplicates = 20

// Duplicates lists other files with the same content that the caller may
// view. Files outside the caller's rights are left out without a hint.
func (s *AssetService) Duplicates(ctx context.Context, access core.UserAccess, asset core.Asset) ([]core.Asset, error) {
	if asset.Type == core.AssetTypeFolder || asset.Checksum == "" {
		return nil, nil
	}
	same, err := s.assets.SameContent(ctx, asset.Checksum, asset.ID)
	if err != nil {
		return nil, err
	}
	var visible []core.Asset
	for _, other := range same {
		if len(visible) < maxShownDuplicates && access.Allows(core.ElementAsset, other.Path, core.RightView) {
			visible = append(visible, other)
		}
	}
	return visible, nil
}

// visibleDuplicates returns the files with at least one duplicate among
// the files the caller may view. Without this check a row would reveal
// that the same file exists in a folder the caller cannot see.
func (s *AssetService) visibleDuplicates(ctx context.Context, access core.UserAccess) (map[int64]bool, error) {
	all, err := s.assets.DuplicateAssets(ctx)
	if err != nil {
		return nil, err
	}
	byChecksum := map[string][]int64{}
	for _, asset := range all {
		if access.Allows(core.ElementAsset, asset.Path, core.RightView) {
			byChecksum[asset.Checksum] = append(byChecksum[asset.Checksum], asset.ID)
		}
	}
	visible := map[int64]bool{}
	for _, ids := range byChecksum {
		if len(ids) < 2 {
			continue
		}
		for _, id := range ids {
			visible[id] = true
		}
	}
	return visible, nil
}
