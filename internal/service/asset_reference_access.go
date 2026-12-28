package service

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// validateAssetReferences requires the view right on every asset the
// editables reference: any editable type, nested bricks, galleries,
// link values and rich-text anchors ("asset:N"), exactly as the content
// reference index records them. A published reference makes an asset
// publicly downloadable (/asset/{id}, thumbnails), so an editor must
// not be able to publish an asset they cannot see themselves.
//
// References the document already holds (draft or live) stay allowed:
// another editor with the right placed them, and re-saving the page
// must not fail for a colleague with fewer asset rights. Deleted
// assets degrade silently like the other reference checks.
func (s *DocumentService) validateAssetReferences(ctx context.Context, access core.UserAccess, documentID int64, editables []core.DocumentEditable) error {
	if s.brickAssets == nil {
		return nil
	}
	for _, id := range referencedAssetIDs(editables) {
		asset, err := s.brickAssets.Get(ctx, access, id)
		if err == nil && asset != nil {
			err = requireVisibleFolder(ctx, s.brickAssets, access, *asset)
		}
		if err == nil {
			continue
		}
		if !errors.Is(err, core.ErrForbidden) {
			return err
		}
		known, lookupErr := s.documentReferencesAsset(ctx, documentID, id)
		if lookupErr != nil {
			return lookupErr
		}
		if !known {
			return err
		}
	}
	return nil
}

// requireVisibleFolder refuses a folder with files the user cannot see: a
// page that uses the folder may show all of them. Other assets pass.
func requireVisibleFolder(ctx context.Context, assets brickAssetLookup, access core.UserAccess, asset core.Asset) error {
	if access.IsAdmin || asset.Type != core.AssetTypeFolder {
		return nil
	}
	children, err := assets.ListChildren(ctx, core.UserAccess{IsAdmin: true}, asset.ID)
	if err != nil {
		return err
	}
	for _, child := range children {
		if !access.Allows(core.ElementAsset, child.Path, core.RightView) {
			return fmt.Errorf("%w: the folder contains files without view rights", core.ErrForbidden)
		}
		if err := requireVisibleFolder(ctx, assets, access, child); err != nil {
			return err
		}
	}
	return nil
}

// RequireVisibleFolder applies the same rule to asset properties.
func (s *AssetService) RequireVisibleFolder(ctx context.Context, access core.UserAccess, asset core.Asset) error {
	return requireVisibleFolder(ctx, s, access, asset)
}

// referencedAssetIDs collects the asset ids the reference index would
// record, from the editables as sent and in their stored (normalized)
// shape, so encoding variants cannot slip past the check.
func referencedAssetIDs(editables []core.DocumentEditable) []int64 {
	seen := map[int64]struct{}{}
	collect := func(list []core.DocumentEditable) {
		for _, ref := range core.ExtractContentReferences(list) {
			if ref.TargetType == core.RefAsset && ref.TargetID > 0 {
				seen[ref.TargetID] = struct{}{}
			}
		}
	}
	collect(editables)
	normalized := make([]core.DocumentEditable, len(editables))
	for index, editable := range editables {
		normalized[index] = editable
		normalized[index].Data = normalizeEditableData(editable.Data)
	}
	collect(normalized)
	if canonical, _, err := core.NormalizeEditables(normalized, nil); err == nil {
		collect(canonical)
	}
	ids := make([]int64, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(a, b int) bool { return ids[a] < ids[b] })
	return ids
}

func (s *DocumentService) documentReferencesAsset(ctx context.Context, documentID, assetID int64) (bool, error) {
	if documentID < 1 {
		return false, nil
	}
	sources, err := s.documents.ContentReferenceSources(ctx, core.RefAsset, assetID)
	if err != nil {
		return false, err
	}
	for _, source := range sources {
		if source.DocumentID == documentID {
			return true, nil
		}
	}
	return false, nil
}
