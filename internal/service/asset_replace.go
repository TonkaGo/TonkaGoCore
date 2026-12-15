package service

// Asset replacement (editor-style): a new file replaces the content
// of an existing asset — same ID, same path, relations keep working;
// the old content stays available as a version (§5.7).

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/events"
)

// ReplaceFile stores the uploaded content as the new current version
// of an existing asset (kind replace). The MIME type is detected from
// the content; images carry dimensions again.
func (s *AssetService) ReplaceFile(ctx context.Context, access core.UserAccess, userID int64, id int64, filename string, content io.ReadCloser) (core.Asset, error) {
	asset, err := s.assets.Get(ctx, id)
	if err != nil {
		return core.Asset{}, err
	}
	if asset == nil {
		return core.Asset{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightSave); err != nil {
		return core.Asset{}, err
	}
	// Replacing content is an upload like any other: the direct
	// endpoint and chunk finalize both funnel through here.
	if !access.HasPermission(PermissionAssetsUpload) {
		return core.Asset{}, core.ErrForbidden
	}
	if asset.Locked {
		return core.Asset{}, fmt.Errorf("%w: Asset ist gesperrt", core.ErrConflict)
	}
	if asset.Type == core.AssetTypeFolder {
		return core.Asset{}, fmt.Errorf("%w: Ordner haben keinen Inhalt", core.ErrConflict)
	}
	if err := validateFilename(filename); err != nil {
		return core.Asset{}, err
	}
	if err := validateUploadExtension(filename); err != nil {
		return core.Asset{}, err
	}
	ext := filenameExtension(filename)
	stream, head, mimeType, svgWidth, svgHeight, err := prepareUploadStream(content, ext)
	if err != nil {
		return core.Asset{}, err
	}
	if !sameTypeFamily(mimeType, asset.MimeType) {
		return core.Asset{}, fmt.Errorf("%w: Typ wechselt (%s → %s) — neues Asset anlegen", core.ErrConflict, asset.MimeType, mimeType)
	}
	checksum, size, err := s.binary.Save(ctx, stream, ext)
	if err != nil {
		return core.Asset{}, err
	}
	storageKey := storageKeyFor(checksum, ext)
	var width, height *int32
	if asset.Type == core.AssetTypeImage {
		if svgWidth != nil {
			width, height = svgWidth, svgHeight
		} else {
			width, height = imageSize(head)
		}
	}
	updated, err := s.assets.UpdateFile(ctx, id, checksum, storageKey, size, width, height)
	if err != nil {
		return core.Asset{}, err
	}
	if err := s.versions.InsertAssetVersion(ctx, id, s.nextVersion(ctx, id), "replace", checksum, storageKey, size, width, height, &userID, asset.Metadata); err != nil {
		return core.Asset{}, err
	}
	s.clearRenditions(ctx, id)
	s.emitEvent(events.Event{Type: events.TypeAssetUploaded, Kind: events.KindAsset, ID: id})
	return updated, nil
}

// sameTypeFamily reports whether the new MIME type stays in the same
// family as the old one (image→image, video→video, ...).
func sameTypeFamily(newMime, oldMime string) bool {
	if oldMime == "" {
		return true
	}
	if newMime == oldMime {
		return true
	}
	// text/plain vs text/csv etc. stay within the text family; the
	// vendor prefix before the slash decides.
	return strings.SplitN(newMime, "/", 2)[0] == strings.SplitN(oldMime, "/", 2)[0]
}
