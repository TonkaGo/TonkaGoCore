package service

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
)

// Deleting single versions from the history: needs the save right, for
// objects and assets also an unlocked element. Protected versions stay (see the store queries).

type versionDeleter interface {
	Get(ctx context.Context, elementType core.ElementType, elementID int64, number int) (*versioning.Version, error)
	DeleteOne(ctx context.Context, elementType core.ElementType, elementID int64, number int) (bool, error)
}

func deleteVersion(ctx context.Context, versions versionDeleter, elementType core.ElementType, id int64, number int, userID int64) error {
	deleted, err := versions.DeleteOne(ctx, elementType, id, number)
	if err != nil {
		return err
	}
	if !deleted {
		version, err := versions.Get(ctx, elementType, id, number)
		if err != nil {
			return err
		}
		if version == nil {
			return core.ErrNotFound
		}
		return fmt.Errorf("%w: The newest, the published, pinned and scheduled versions cannot be deleted", core.ErrConflict)
	}
	slog.InfoContext(ctx, "version deleted", "kind", elementType, "id", id, "version", number, "user", userID)
	return nil
}

// DeleteVersion removes one version of a document. The document lock only
// protects the tree node (move, rename, delete), like for saving.
func (s *DocumentService) DeleteVersion(ctx context.Context, access core.UserAccess, userID, id int64, number int) error {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return err
	}
	if document == nil {
		return core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightSave); err != nil {
		return err
	}
	return deleteVersion(ctx, s.versions, core.ElementDocument, id, number, userID)
}

// DeleteVersion removes one version of an object.
func (s *ObjectService) DeleteVersion(ctx context.Context, access core.UserAccess, userID, id int64, number int) error {
	object, err := s.objects.Get(ctx, id)
	if err != nil {
		return err
	}
	if object == nil {
		return core.ErrNotFound
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightSave); err != nil {
		return err
	}
	if object.Locked {
		return fmt.Errorf("%w: The object is write-protected", core.ErrConflict)
	}
	return deleteVersion(ctx, s.versions, core.ElementObject, id, number, userID)
}

// ErrOriginalVersion refuses to delete an original without a confirmation.
var ErrOriginalVersion = fmt.Errorf("%w: This is an uploaded original. Confirm that you want to delete it", core.ErrConflict)

// DeleteVersion removes one version of an asset. The current file stays. An
// uploaded original cannot come back from an edit, so it needs the confirmation
// and, like deleting the asset itself, the delete right.
func (s *AssetService) DeleteVersion(ctx context.Context, access core.UserAccess, userID, id int64, number int, confirmOriginal bool) error {
	asset, err := s.assets.Get(ctx, id)
	if err != nil {
		return err
	}
	if asset == nil {
		return core.ErrNotFound
	}
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightSave); err != nil {
		return err
	}
	if asset.Locked {
		return fmt.Errorf("%w: Asset is locked", core.ErrConflict)
	}
	versions, err := s.versions.ListAssetVersions(ctx, id)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(versions, func(version core.AssetVersion) bool { return version.Version == number })
	if index < 0 {
		return core.ErrNotFound
	}
	if number != versions[0].Version && versions[index].Original() {
		if err := requireRight(access, core.ElementAsset, asset.Path, core.RightDelete); err != nil {
			return err
		}
		if !confirmOriginal {
			return ErrOriginalVersion
		}
	}
	deleted, err := s.versions.DeleteAssetVersion(ctx, id, number)
	if err != nil {
		return err
	}
	if !deleted {
		return fmt.Errorf("%w: The current version cannot be deleted", core.ErrConflict)
	}
	slog.InfoContext(ctx, "version deleted", "kind", core.ElementAsset, "id", id, "version", number, "user", userID)
	// The version is gone; content that stays is found by cleanup-orphans.
	if err := s.releaseContent(ctx, []string{versions[index].StorageKey}); err != nil {
		slog.WarnContext(ctx, "content of a deleted version not removed", "id", id, "version", number, "error", err)
	}
	return nil
}
