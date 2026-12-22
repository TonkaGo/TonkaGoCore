package bundlehost

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// ImageForEdit implements bundle.ImageAssetHost (view right).
func (h *Host) ImageForEdit(ctx context.Context, access bundle.Access, id int64, maxSide int) ([]byte, int, int, error) {
	if h.assets == nil {
		return nil, 0, 0, core.ErrNotFound
	}
	if !access.Valid() {
		return nil, 0, 0, bundle.ErrNoAccess
	}
	return h.assets.ImageForEdit(ctx, h.toCoreAccess(access), id, maxSide)
}

// SaveImageVersion implements bundle.ImageAssetHost: only on behalf of a
// real user (never system access), with that user's save right.
func (h *Host) SaveImageVersion(ctx context.Context, access bundle.Access, id int64, data []byte) (result *bundle.Asset, writeErr error) {
	ctx = h.writeContext(ctx, access, "SaveImageVersion")
	defer h.deniedWrite(ctx, &writeErr)
	if h.assets == nil {
		return nil, core.ErrNotFound
	}
	if !access.Valid() {
		return nil, bundle.ErrNoAccess
	}
	if access.IsSystem() {
		return nil, fmt.Errorf("%w: Bilder nur im Auftrag eines Benutzers ersetzen", core.ErrForbidden)
	}
	asset, err := h.assets.ReplaceImage(ctx, h.toCoreAccess(access), access.UserID(), id, data)
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "bundle image version saved", "bundle", h.key, "user", access.UserID(), "asset", id)
	return imageAsset(asset), nil
}

// ImportImage implements bundle.ImageImportHost: only on behalf of a real
// user, with that user's upload and create rights.
func (h *Host) ImportImage(ctx context.Context, access bundle.Access, image bundle.ImageImport) (result *bundle.Asset, writeErr error) {
	ctx = h.writeContext(ctx, access, "ImportImage")
	defer h.deniedWrite(ctx, &writeErr)
	if h.assets == nil {
		return nil, core.ErrNotFound
	}
	if !access.Valid() {
		return nil, bundle.ErrNoAccess
	}
	if access.IsSystem() {
		return nil, fmt.Errorf("%w: Bilder nur im Auftrag eines Benutzers importieren", core.ErrForbidden)
	}
	asset, err := h.assets.ImportImage(ctx, h.toCoreAccess(access), access.UserID(), service.ImageImport(image))
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "bundle image imported", "bundle", h.key, "user", access.UserID(), "asset", asset.ID)
	return imageAsset(asset), nil
}

// ImportVideo implements bundle.VideoImportHost: only on behalf of a real
// user, with that user's upload and create rights.
func (h *Host) ImportVideo(ctx context.Context, access bundle.Access, video bundle.VideoImport) (result *bundle.Asset, writeErr error) {
	ctx = h.writeContext(ctx, access, "ImportVideo")
	defer h.deniedWrite(ctx, &writeErr)
	if h.assets == nil {
		return nil, core.ErrNotFound
	}
	if !access.Valid() {
		return nil, bundle.ErrNoAccess
	}
	if access.IsSystem() {
		return nil, fmt.Errorf("%w: Videos nur im Auftrag eines Benutzers importieren", core.ErrForbidden)
	}
	asset, err := h.assets.ImportVideo(ctx, h.toCoreAccess(access), access.UserID(), service.VideoImport(video))
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "bundle video imported", "bundle", h.key, "user", access.UserID(), "asset", asset.ID)
	return imageAsset(asset), nil
}

func imageAsset(asset core.Asset) *bundle.Asset {
	out := &bundle.Asset{ID: asset.ID, Path: asset.Path, Filename: asset.Filename, Type: asset.Type, MimeType: asset.MimeType}
	if asset.Width != nil {
		out.Width = int(*asset.Width)
	}
	if asset.Height != nil {
		out.Height = int(*asset.Height)
	}
	return out
}

var (
	_ bundle.ImageAssetHost  = (*Host)(nil)
	_ bundle.ImageImportHost = (*Host)(nil)
	_ bundle.VideoImportHost = (*Host)(nil)
)

func (h *Host) AssetAvailability(ctx context.Context, access bundle.Access, ids []int64) (map[int64]bool, error) {
	if h.assets == nil {
		return nil, core.ErrNotFound
	}
	if len(ids) > bundle.AssetCheckBatchSize {
		return nil, core.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return h.assets.AssetAvailability(ctx, h.toCoreAccess(access), ids)
}

func (h *Host) GetAsset(ctx context.Context, access bundle.Access, id int64) (*bundle.Asset, error) {
	if h.assets == nil {
		return nil, core.ErrNotFound
	}
	asset, err := h.assets.Get(ctx, h.toCoreAccess(access), id)
	if err != nil || asset == nil {
		return nil, err
	}
	out := &bundle.Asset{ID: asset.ID, Path: asset.Path, Filename: asset.Filename, Type: asset.Type, MimeType: asset.MimeType}
	if asset.Width != nil {
		out.Width = int(*asset.Width)
	}
	if asset.Height != nil {
		out.Height = int(*asset.Height)
	}
	return out, nil
}
