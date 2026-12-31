package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/events"
	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
	"github.com/TonkaGo/TonkaGoCore/internal/imaging"
	"github.com/TonkaGo/TonkaGoCore/internal/storage"
)

// Permission guarding asset uploads and deletion (ARCHITECTURE.md §5.1);
// viewing assets follows the workspace rights.
const PermissionAssetsUpload = "assets.upload"

// AssetBinaryStore is the storage the asset service needs (content by
// checksum key).
type AssetBinaryStore interface {
	Save(ctx context.Context, r io.Reader, ext string) (checksum string, size int64, err error)
	SaveKey(ctx context.Context, key string, r io.Reader) error
	SaveKeyWithChecksum(ctx context.Context, key string, r io.Reader) (string, int64, error)
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	DeletePrefix(ctx context.Context, prefix string) error
	RemoveUnused(ctx context.Context, key string) (int64, error)
}

// AssetTreeStore is the asset persistence the service needs.
type AssetTreeStore interface {
	AssetPathsByID(ctx context.Context, ids []int64) (map[int64]string, error)
	AssetIDsByType(ctx context.Context, kind string) ([]int64, error)
	Create(ctx context.Context, asset core.NewAsset) (core.Asset, error)
	CreateFolder(ctx context.Context, asset core.NewAsset) (core.Asset, error)
	Get(ctx context.Context, id int64) (*core.Asset, error)
	GetByPath(ctx context.Context, path string) (*core.Asset, error)
	ListChildren(ctx context.Context, parentID int64) ([]core.Asset, error)
	ListRoots(ctx context.Context) ([]core.Asset, error)
	Search(ctx context.Context, term string, limit, offset int32) ([]core.Asset, error)
	// Studio grid over all assets (recursively), paginated and sorted.
	SearchGrid(ctx context.Context, filter core.AssetGridFilter, limit, offset int32) ([]core.Asset, error)
	CountGrid(ctx context.Context, filter core.AssetGridFilter) (int64, error)
	// SameContent lists other files with the checksum, DuplicateAssets
	// all files whose content exists more than once.
	SameContent(ctx context.Context, checksum string, id int64) ([]core.Asset, error)
	DuplicateAssets(ctx context.Context) ([]core.Asset, error)
	CountChildren(ctx context.Context, id int64) (int, error)
	UpdateMetadata(ctx context.Context, id int64, metadata json.RawMessage) (core.Asset, error)
	UpdateFile(ctx context.Context, id int64, checksum, storageKey string, sizeBytes int64, width, height *int32) (core.Asset, error)
	Rename(ctx context.Context, id int64, filename, path, oldPath string) (core.Asset, error)
	MoveAsset(ctx context.Context, id int64, parentID *int64, newPath, oldPath string) error
	Reorder(ctx context.Context, parentID *int64, ids []int64) error
	SetLocked(ctx context.Context, id int64, locked bool) (core.Asset, error)
	Delete(ctx context.Context, id int64) error
	CheckEditors(ctx context.Context, ids []int64, writer int64) error
	// DeleteSubtree removes the whole subtree in one transaction
	// (relations mirror rows sourced by the deleted assets go
	// with them; referenced documents/objects stay untouched).
	DeleteSubtree(ctx context.Context, ids []int64) error
	// HasPublicReference reports whether published content references the asset.
	HasPublicReference(ctx context.Context, id int64) (bool, error)
	// OriginalLinked reports whether published content links the file itself.
	OriginalLinked(ctx context.Context, id int64) (bool, error)
	// UsedByPublishedObject reports whether a published object uses the asset.
	UsedByPublishedObject(ctx context.Context, id int64) (bool, error)
	// UsedByPublishedPage reports whether a published page may output the
	// asset through a property or a selected folder.
	UsedByPublishedPage(ctx context.Context, id int64) (bool, error)
}

// AssetVersionsStore persists asset versions (§5.7).
type AssetVersionsStore interface {
	InsertAssetVersion(ctx context.Context, assetID int64, version int, kind, checksum, storageKey string, sizeBytes int64, width, height *int32, userID *int64, metadata json.RawMessage) error
	ListAssetVersions(ctx context.Context, assetID int64) ([]core.AssetVersion, error)
	DeleteAssetVersion(ctx context.Context, assetID int64, version int) (bool, error)
	AssetVersionsForCleanup(ctx context.Context, keep int) (map[int64][]core.AssetVersion, map[int64][]versioning.VersionMeta, error)
	DeleteAssetVersions(ctx context.Context, assetID int64, numbers []int) (int64, error)
	ReferencedStorageKeys(ctx context.Context) ([]string, error)
}

// AssetService implements the asset use cases: folders, uploads with
// content-based type detection, metadata editing, file replacement as
// new versions, restore from the recycle bin and deletion with usage
// check.
type AssetService struct {
	dependencies *DependenciesService
	assets       AssetTreeStore
	versions     AssetVersionsStore
	binary       AssetBinaryStore
	emit         func(events.Event)
	extras       extrasCleaner
	workflows    extrasCleaner
	recycle      recycleBinWriter
	hooks        hookRunner
	renditions   renditionCleaner
	notifier     assetNotifier
	userLookup   assetUserLookup
}

// renditionCleaner drops the derived renditions (poster frames and
// transcodes) of an asset whose file content changed.
type renditionCleaner interface {
	DeleteRenditionsForAsset(ctx context.Context, assetID int64) error
}

// SetRenditionCleaner wires the video-rendition cleanup (optional).
func (s *AssetService) SetRenditionCleaner(clean renditionCleaner) {
	s.renditions = clean
}

// assetNotifier inserts an inbox notification for one user (the
// notifications service in production wiring).
type assetNotifier interface {
	Notify(ctx context.Context, userID int64, title, body, kind string) (core.Notification, error)
}

// assetUserLookup resolves a username to its user row (sharing).
type assetUserLookup interface {
	FindByUsername(ctx context.Context, username string) (*core.User, error)
}

// SetSharing wires the notification sharing dependencies (optional;
// without them ShareAsset reports unavailable).
func (s *AssetService) SetSharing(notifier assetNotifier, lookup assetUserLookup) {
	s.notifier = notifier
	s.userLookup = lookup
}

// clearRenditions removes stale video renditions after a file
// replace/restore; previews regenerate lazily on next request.
func (s *AssetService) clearRenditions(ctx context.Context, assetID int64) {
	if s.renditions != nil {
		_ = s.renditions.DeleteRenditionsForAsset(ctx, assetID)
	}
	// The stored files of the old state (renditions, posters) go with the rows;
	// the new state is rendered again by the queue.
	_ = s.binary.DeletePrefix(ctx, fmt.Sprintf("video-thumbs/%d/", assetID))
}

// SetHooks wires the lifecycle hook registry (optional).
func (s *AssetService) SetHooks(runner hookRunner) {
	s.hooks = runner
}

func NewAssetService(assets AssetTreeStore, versions AssetVersionsStore, binary AssetBinaryStore) *AssetService {
	return &AssetService{assets: assets, versions: versions, binary: binary}
}

// SetExtrasCleanup wires the extras cleanup (optional).
func (s *AssetService) SetExtrasCleanup(clean extrasCleaner) {
	s.extras = clean
}

// SetWorkflowCleanup wires the workflow-state cleanup (optional).
func (s *AssetService) SetWorkflowCleanup(clean extrasCleaner) {
	s.workflows = clean
}

// SetRecycleBin wires the recycle bin snapshot writer (optional).
func (s *AssetService) SetRecycleBin(write recycleBinWriter) {
	s.recycle = write
}

func (s *AssetService) recycleSnapshot(ctx context.Context, asset *core.Asset, userID int64) {
	if s.recycle == nil {
		return
	}
	payload, err := json.Marshal(asset)
	if err != nil {
		return
	}
	s.recycle(ctx, core.NewRecycleBinEntry{
		ElementKind: core.ElementKindAsset,
		ElementID:   asset.ID,
		Path:        asset.Path,
		KeyName:     asset.Filename,
		ElementType: asset.Type,
		Payload:     payload,
		DeletedBy:   userID,
	})
}

// removeDerived deletes the generated files of a removed asset: image
// thumbnails (thumbs/<id>/), video renditions and posters. They are derived
// from the original, so a restored asset renders them again on demand.
func (s *AssetService) removeDerived(ctx context.Context, asset core.Asset) {
	switch asset.Type {
	case core.AssetTypeImage:
		_ = s.binary.DeletePrefix(ctx, fmt.Sprintf("thumbs/%d/", asset.ID))
	case core.AssetTypeVideo:
		s.clearRenditions(ctx, asset.ID)
		_ = s.binary.DeletePrefix(ctx, fmt.Sprintf("video-thumbs/%d/", asset.ID))
	}
}

func (s *AssetService) cleanupExtras(ctx context.Context, id int64) {
	if s.extras != nil {
		_ = s.extras(ctx, core.ElementKindAsset, id)
	}
	if s.workflows != nil {
		_ = s.workflows(ctx, core.ElementKindAsset, id)
	}
}

// SetEmitter wires the studio event hub (optional).
func (s *AssetService) SetEmitter(emit func(events.Event)) {
	s.emit = emit
}

// emitEvent publishes an event when an emitter is wired (nil-safe).
func (s *AssetService) emitEvent(event events.Event) {
	if s.emit != nil {
		s.emit(event)
	}
}

// ListRoots returns the root nodes; it requires can_list on the root.
func (s *AssetService) ListRoots(ctx context.Context, access core.UserAccess) ([]core.Asset, error) {
	if err := requireRight(access, core.ElementAsset, "/", core.RightList); err != nil {
		return nil, err
	}
	roots, err := s.assets.ListRoots(ctx)
	if err != nil {
		return nil, err
	}
	return listableOnly(access, core.ElementAsset, roots, func(a core.Asset) string { return a.Path }), nil
}

// ListChildren returns the children of a node; it requires can_list.
func (s *AssetService) ListChildren(ctx context.Context, access core.UserAccess, parentID int64) ([]core.Asset, error) {
	parent, err := s.assets.Get(ctx, parentID)
	if err != nil {
		return nil, err
	}
	if parent == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementAsset, parent.Path, core.RightList); err != nil {
		return nil, err
	}
	children, err := s.assets.ListChildren(ctx, parentID)
	if err != nil {
		return nil, err
	}
	return listableOnly(access, core.ElementAsset, children, func(a core.Asset) string { return a.Path }), nil
}

// FolderImages returns visible image IDs directly inside an asset folder.
func (s *AssetService) FolderImages(ctx context.Context, access core.UserAccess, folderID int64) ([]int64, error) {
	folder, err := s.Get(ctx, access, folderID)
	if err != nil {
		return nil, fmt.Errorf("load asset folder: %w", err)
	}
	if folder == nil {
		return nil, core.ErrNotFound
	}
	if folder.Type != core.AssetTypeFolder {
		return nil, fmt.Errorf("%w: asset is not a folder", core.ErrInvalid)
	}
	children, err := s.ListChildren(ctx, access, folderID)
	if err != nil {
		return nil, fmt.Errorf("list asset folder: %w", err)
	}
	ids := make([]int64, 0, len(children))
	for _, child := range children {
		if child.Type == core.AssetTypeImage && access.Allows(core.ElementAsset, child.Path, core.RightView) {
			ids = append(ids, child.ID)
		}
	}
	return ids, nil
}

// FolderAssets lists visible children, optionally including descendants and
// restricting the returned assets to one type. Unreadable subtrees are omitted.
func (s *AssetService) FolderAssets(ctx context.Context, access core.UserAccess, folderID int64, recursive bool, assetType string) ([]core.Asset, error) {
	switch assetType {
	case "", core.AssetTypeFolder, core.AssetTypeImage, core.AssetTypeDocument, core.AssetTypeVideo, core.AssetTypeAudio, core.AssetTypeOther:
	default:
		return nil, fmt.Errorf("%w: invalid asset type %q", core.ErrInvalid, assetType)
	}
	folder, err := s.Get(ctx, access, folderID)
	if err != nil {
		return nil, fmt.Errorf("load asset folder: %w", err)
	}
	if folder == nil {
		return nil, core.ErrNotFound
	}
	if folder.Type != core.AssetTypeFolder {
		return nil, fmt.Errorf("%w: asset is not a folder", core.ErrInvalid)
	}
	result := []core.Asset{}
	pending := []int64{folderID}
	seen := map[int64]bool{folderID: true}
	for len(pending) > 0 {
		id := pending[0]
		pending = pending[1:]
		children, err := s.ListChildren(ctx, access, id)
		if err != nil {
			return nil, fmt.Errorf("list asset folder %d: %w", id, err)
		}
		for _, child := range children {
			if !access.Allows(core.ElementAsset, child.Path, core.RightView) {
				continue
			}
			if assetType == "" || child.Type == assetType {
				result = append(result, child)
			}
			if recursive && child.Type == core.AssetTypeFolder && access.Allows(core.ElementAsset, child.Path, core.RightList) {
				if seen[child.ID] {
					return nil, fmt.Errorf("cycle in asset tree at %d", child.ID)
				}
				seen[child.ID] = true
				pending = append(pending, child.ID)
			}
		}
	}
	return result, nil
}

// Get returns an asset; it requires can_view.
func (s *AssetService) Get(ctx context.Context, access core.UserAccess, id int64) (*core.Asset, error) {
	asset, err := s.assets.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if asset != nil {
		if err := requireRight(access, core.ElementAsset, asset.Path, core.RightView); err != nil {
			return nil, err
		}
	}
	return asset, nil
}

// GetByPath resolves one asset by its path (template helper
// lookup); missing paths read as (nil, nil) like other lookups.
func (s *AssetService) GetByPath(ctx context.Context, access core.UserAccess, path string) (*core.Asset, error) {
	asset, err := s.assets.GetByPath(ctx, path)
	if err != nil {
		return nil, err
	}
	if asset == nil {
		return nil, nil
	}
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightView); err != nil {
		return nil, err
	}
	return asset, nil
}

// OpenContent returns the binary content of an asset; it requires
// can_view. The caller is responsible for closing the reader.
func (s *AssetService) OpenContent(ctx context.Context, access core.UserAccess, id int64) (core.Asset, io.ReadCloser, error) {
	asset, err := s.Get(ctx, access, id)
	if err != nil {
		return core.Asset{}, nil, err
	}
	if asset == nil || asset.StorageKey == "" {
		return core.Asset{}, nil, core.ErrNotFound
	}
	reader, err := s.binary.Open(ctx, asset.StorageKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return core.Asset{}, nil, core.ErrNotFound
		}
		return core.Asset{}, nil, err
	}
	return *asset, reader, nil
}

// PublicFolderImages lists the images of a folder that a public
// page may show (PageMayShow).
func (s *AssetService) PublicFolderImages(ctx context.Context, id int64) ([]int64, error) {
	ids, err := s.FolderImages(ctx, core.UserAccess{IsAdmin: true}, id)
	if err != nil {
		return nil, err
	}
	public := make([]int64, 0, len(ids))
	for _, assetID := range ids {
		if ok, err := s.PageMayShow(ctx, assetID); err == nil && ok {
			public = append(public, assetID)
		}
	}
	return public, nil
}

// PublicFolderAssets lists the subfolders and the files of a folder
// that a public page may show (PageMayShow).
func (s *AssetService) PublicFolderAssets(ctx context.Context, id int64, recursive bool, kind string) ([]core.Asset, error) {
	assets, err := s.FolderAssets(ctx, core.UserAccess{IsAdmin: true}, id, recursive, kind)
	if err != nil {
		return nil, err
	}
	public := make([]core.Asset, 0, len(assets))
	for _, asset := range assets {
		if asset.Type != core.AssetTypeFolder {
			if ok, err := s.PageMayShow(ctx, asset.ID); err != nil || !ok {
				continue
			}
		}
		public = append(public, asset)
	}
	return public, nil
}

// HasPublicReference reports whether published content references
// the asset (used by public template lookups to gate metadata).
func (s *AssetService) HasPublicReference(ctx context.Context, id int64) (bool, error) {
	return s.assets.HasPublicReference(ctx, id)
}

// OpenContentPublic returns the binary content of an asset without a
// rights check — for the public delivery of explicitly published asset
// links (/asset/{id}). signed marks a request with a valid signed link
// (AssetLinkSigned). The caller is responsible for closing the reader.
func (s *AssetService) OpenContentPublic(ctx context.Context, id int64, signed bool) (core.Asset, io.ReadCloser, error) {
	asset, err := s.assets.Get(ctx, id)
	if err != nil {
		return core.Asset{}, nil, err
	}
	if asset == nil || asset.Type == core.AssetTypeFolder || asset.StorageKey == "" {
		return core.Asset{}, nil, core.ErrNotFound
	}
	// Public delivery needs a published reference (asset link document
	// or editable relation) or a signed link; everything else stays
	// behind the session. The original of an image also needs a link of
	// its own, showing the image only releases its thumbnails.
	public, err := s.publiclyDeliverable(ctx, id, signed)
	if err != nil {
		return core.Asset{}, nil, err
	}
	if public && !signed && originalNeedsLink(asset) {
		if public, err = s.assets.OriginalLinked(ctx, id); err != nil {
			return core.Asset{}, nil, err
		}
	}
	if !public {
		return core.Asset{}, nil, core.ErrNotFound
	}
	reader, err := s.binary.Open(ctx, asset.StorageKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return core.Asset{}, nil, core.ErrNotFound
		}
		return core.Asset{}, nil, err
	}
	return *asset, reader, nil
}

// AssetGrid is one page of the studio asset grid with pagination
// metadata.
type AssetGrid struct {
	Items   []core.Asset
	Page    int
	PerPage int
	Total   int64
	Pages   int
}

// Grid returns the studio asset grid: search, filters, order and one page.
// Without a folder it covers all assets, otherwise the direct children.
func (s *AssetService) Grid(ctx context.Context, access core.UserAccess, filter core.AssetGridFilter) (AssetGrid, error) {
	var licenseOK bool
	filter.LicenseFrom, filter.LicenseTo, licenseOK = licenseRange(filter.License, time.Now())
	if !licenseOK || !slices.Contains([]string{"", "title", "alt", "copyright", "license"}, filter.Missing) || filter.TagID < 0 ||
		(filter.UpdatedFrom != "" && !validGridDate(filter.UpdatedFrom)) || (filter.UpdatedTo != "" && !validGridDate(filter.UpdatedTo)) {
		return AssetGrid{}, fmt.Errorf("%w: Invalid filter", core.ErrInvalid)
	}
	folderID, page, perPage := filter.FolderID, filter.Page, filter.PerPage
	scope := "/"
	if folderID != nil {
		folder, err := s.assets.Get(ctx, *folderID)
		if err != nil {
			return AssetGrid{}, err
		}
		if folder == nil || folder.Type != core.AssetTypeFolder {
			return AssetGrid{}, core.ErrNotFound
		}
		scope = folder.Path
	}
	if err := requireRight(access, core.ElementAsset, scope, core.RightList); err != nil {
		return AssetGrid{}, err
	}
	if perPage < 1 {
		perPage = 25
	}
	if perPage > 100 {
		perPage = 100
	}
	if page < 1 {
		page = 1
	}
	// Whitelist the sort inputs for the query's CASE ordering.
	column := "path"
	switch filter.Sort {
	case "filename", "size", "updated", "versions", "storage":
		column = filter.Sort
	}
	direction := "asc"
	if filter.Direction == "desc" {
		direction = "desc"
	}
	// Stream the matching rows in bounded batches, drop rows outside
	// the caller's view rights and paginate while streaming (parity
	// with the document grid).
	const batchSize = 500
	if page-1 > (1<<31-1)/perPage {
		return AssetGrid{}, core.ErrInvalid
	}
	start := (page - 1) * perPage
	items := []core.Asset{}
	total := 0
	// Usage columns (size incl. folder sums, versions, storage) are
	// computed, not stored: those sorts collect every visible match and
	// order it here; other sorts stream and paginate in the query.
	var linkedIDs []int64
	var usage map[int64]core.AssetUsage
	if statsStore, ok := s.assets.(assetStatsStore); ok {
		stats, err := statsStore.Stats(ctx)
		if err != nil {
			return AssetGrid{}, err
		}
		usage = computeAssetUsage(stats, s.thumbnailSizes(ctx), func(p string) bool {
			return access.Allows(core.ElementAsset, p, core.RightView)
		})
	}
	if usage != nil {
		targets, err := s.dependencies.gridTargets(ctx, access, core.ElementKindAsset)
		if err != nil {
			return AssetGrid{}, err
		}
		if targets != nil {
			for id, u := range usage {
				u.Linked = new(targets[id])
				usage[id] = u
			}
			if filter.Sort == "linked" {
				column = "linked"
				linkedIDs = make([]int64, 0, len(targets))
				for id := range targets {
					linkedIDs = append(linkedIDs, id)
				}
			}
		}
	}
	usageSort := usage != nil && isAssetUsageSort(column)
	sqlColumn := column
	if usageSort {
		sqlColumn = "path"
	}
	filter.Sort, filter.Direction, filter.LinkedIDs = sqlColumn, direction, linkedIDs
	// Admins can see every row. For database sorts, count once and only
	// hydrate the requested page. Restricted listings still filter before paging.
	if access.IsAdmin && !usageSort {
		count, err := s.assets.CountGrid(ctx, filter)
		if err != nil {
			return AssetGrid{}, err
		}
		total = int(count)
		if start >= 0 && int64(start) < count {
			items, err = s.assets.SearchGrid(ctx, filter, int32(perPage), int32(start))
			if err != nil {
				return AssetGrid{}, err
			}
		}
	} else {
		var collected []core.Asset
		var duplicates map[int64]bool
		if filter.Duplicates && !access.IsAdmin {
			var err error
			if duplicates, err = s.visibleDuplicates(ctx, access); err != nil {
				return AssetGrid{}, err
			}
		}
		for offset := int32(0); ; offset += batchSize {
			matched, err := s.assets.SearchGrid(ctx, filter, batchSize, offset)
			if err != nil {
				return AssetGrid{}, err
			}
			if len(matched) == 0 {
				break
			}
			for _, item := range matched {
				if !access.Allows(core.ElementAsset, item.Path, core.RightView) || (duplicates != nil && !duplicates[item.ID]) {
					continue
				}
				if usageSort {
					collected = append(collected, item)
					total++
					continue
				}
				if total >= start && len(items) < perPage {
					items = append(items, item)
				}
				total++
			}
			if len(matched) < batchSize {
				break
			}
		}
		if usageSort {
			sortAssetsByUsage(collected, usage, column, direction)
			if start < len(collected) {
				items = collected[start:min(start+perPage, len(collected))]
			}
		}
	}
	for i := range items {
		if u, ok := usage[items[i].ID]; ok {
			items[i].Usage = &u
		}
	}
	pages := total / perPage
	if total%perPage > 0 {
		pages++
	}
	return AssetGrid{Items: items, Page: page, PerPage: perPage, Total: int64(total), Pages: pages}, nil
}

// CreateFolder adds a folder node.
func (s *AssetService) CreateFolder(ctx context.Context, access core.UserAccess, userID int64, parentID *int64, filename string) (core.Asset, error) {
	if err := validateFilename(filename); err != nil {
		return core.Asset{}, err
	}
	path, err := s.buildPath(ctx, parentID, filename)
	if err != nil {
		return core.Asset{}, err
	}
	if err := requireRight(access, core.ElementAsset, parentPathOfAsset(parentID, path), core.RightCreate); err != nil {
		return core.Asset{}, err
	}
	// Folder uploads recreate the tree per file: an already existing
	// folder at this path is a conflict, never a raw DB error.
	if existing, err := s.assets.GetByPath(ctx, path); err != nil {
		return core.Asset{}, err
	} else if existing != nil {
		return core.Asset{}, fmt.Errorf("%w: %s already exists", core.ErrConflict, path)
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindAsset, hooks.ActionCreate, 0, path, userID); err != nil {
		return core.Asset{}, err
	}
	created, err := s.assets.CreateFolder(ctx, core.NewAsset{
		ParentID:  parentID,
		Filename:  filename,
		Path:      path,
		Type:      core.AssetTypeFolder,
		CreatedBy: &userID,
	})
	if err != nil {
		return core.Asset{}, err
	}
	runHookAfter(s.hooks, ctx, core.ElementKindAsset, hooks.ActionCreate, created.ID, created.Path, userID)
	return created, nil
}

// Upload stores a file and creates the asset with its first version. The
// MIME type is detected from the content, not from the filename.
// Executable and script files are refused to prevent code injection.
// prepareUploadStream validates upload content and returns the
// stream to persist. Type detection and the content checks only
// need the head of the file (magic bytes + the first 8 KiB of
// text); everything else streams straight to storage, so chunked
// multi-GB uploads never sit in memory. SVG is the exception:
// sanitizing needs the whole document, buffered with a 64 MiB
// guard. head carries the bytes the checks ran on (image
// dimensions for raster images).
func prepareUploadStream(content io.Reader, ext string) (stream io.Reader, head []byte, mimeType string, width, height *int32, err error) {
	// Keep the same 1 MiB inspection window without repeatedly copying
	// a growing slice. Small files do not need the full allocation.
	const initial = 32 << 10
	const maximum = 1 << 20
	var prefix bytes.Buffer
	prefix.Grow(initial + bytes.MinRead)
	_, err = prefix.ReadFrom(io.LimitReader(content, initial))
	if err == nil && prefix.Len() == initial {
		prefix.Grow(maximum - initial + bytes.MinRead)
		_, err = prefix.ReadFrom(io.LimitReader(content, maximum-initial))
	}
	headBuf := prefix.Bytes()
	if err != nil {
		return nil, nil, "", nil, nil, fmt.Errorf("read upload: %w", err)
	}
	if len(headBuf) == 0 {
		return nil, nil, "", nil, nil, &ValidationError{Message: "Empty file.", Fields: map[string][]string{"file": {"empty"}}}
	}
	mimeType = http.DetectContentType(headBuf)
	if want := uploadTypes[strings.ToLower(ext)]; want != "" && want != mimeType {
		return nil, nil, "", nil, nil, &ValidationError{Message: "The file content does not match the extension.", Fields: map[string][]string{"file": {"blocked_content"}}}
	}
	// SVG content is sanitized based on the sniffed content, not the
	// filename extension: an SVG document uploaded as .xml (or any
	// other extension) must never reach storage unsanitized.
	if strings.EqualFold(ext, "svg") || isSVGContent(headBuf, mimeType) {
		buffered, err := io.ReadAll(io.LimitReader(io.MultiReader(bytes.NewReader(headBuf), content), 64<<20+1))
		if err != nil {
			return nil, nil, "", nil, nil, fmt.Errorf("read upload: %w", err)
		}
		if len(buffered) > 64<<20 {
			return nil, nil, "", nil, nil, &ValidationError{Message: "SVG file too large (max. 64 MiB).", Fields: map[string][]string{"file": {"too_large"}}}
		}
		sanitized, width, height, err := imaging.SanitizeSVG(buffered)
		if err != nil {
			return nil, nil, "", nil, nil, &ValidationError{Message: "Invalid or unsafe SVG file.", Fields: map[string][]string{"file": {"invalid_svg"}}}
		}
		mimeType = "image/svg+xml"
		if err := validateUploadContent(sanitized, mimeType); err != nil {
			return nil, nil, "", nil, nil, err
		}
		return bytes.NewReader(sanitized), sanitized, mimeType, &width, &height, nil
	}
	if strings.HasPrefix(mimeType, "text/html") {
		return nil, nil, "", nil, nil, &ValidationError{Message: "HTML files must not be uploaded.", Fields: map[string][]string{"file": {"blocked_content"}}}
	}
	if err := validateUploadContent(headBuf, mimeType); err != nil {
		return nil, nil, "", nil, nil, err
	}
	width, height, err = uploadImageSize(headBuf, mimeType)
	if err != nil {
		return nil, nil, "", nil, nil, err
	}
	return io.MultiReader(bytes.NewReader(headBuf), content), headBuf, mimeType, width, height, nil
}

// isSVGContent reports whether the sniffed head looks like an SVG or
// XML document (XML prolog, <svg root, or an XML MIME type whose head
// contains an <svg element).
func isSVGContent(head []byte, mimeType string) bool {
	// Only XML needs the full case-insensitive scan. Binary image uploads
	// can check the opening tag without allocating a lowercase copy of the head.
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(head, []byte{0xef, 0xbb, 0xbf}))
	opening := strings.ToLower(string(trimmed[:min(len(trimmed), 16)]))
	if strings.HasPrefix(opening, "<?xml") || strings.HasPrefix(opening, "<svg") {
		return true
	}
	if mimeType == "text/xml" || mimeType == "image/svg+xml" {
		return strings.Contains(strings.ToLower(string(head)), "<svg")
	}
	return false
}

func (s *AssetService) Upload(ctx context.Context, access core.UserAccess, userID int64, parentID *int64, filename string, content io.Reader) (core.Asset, error) {
	if !access.HasPermission(PermissionAssetsUpload) {
		return core.Asset{}, core.ErrForbidden
	}
	if err := validateFilename(filename); err != nil {
		return core.Asset{}, err
	}
	if err := validateUploadExtension(filename); err != nil {
		return core.Asset{}, err
	}
	path, err := s.buildPath(ctx, parentID, filename)
	if err != nil {
		return core.Asset{}, err
	}
	if err := requireRight(access, core.ElementAsset, parentPathOfAsset(parentID, path), core.RightCreate); err != nil {
		return core.Asset{}, err
	}

	// Reject an existing filename before storing the content.
	if existing, err := s.assets.GetByPath(ctx, path); err != nil {
		return core.Asset{}, err
	} else if existing != nil {
		return core.Asset{}, fmt.Errorf("%w: %s already exists", core.ErrConflict, path)
	}

	return s.storeUpload(ctx, parentID, path, filename, content, &userID, userID)
}

// storeUpload runs the content checks, stores the file and creates the
// asset with its first version (createdBy nil = system).
func (s *AssetService) storeUpload(ctx context.Context, parentID *int64, path, filename string, content io.Reader, createdBy *int64, userID int64) (core.Asset, error) {
	return s.storeUploadWith(ctx, parentID, path, filename, content, json.RawMessage("{}"), createdBy, userID)
}

// storeUploadWith is storeUpload with the first metadata of the asset.
func (s *AssetService) storeUploadWith(ctx context.Context, parentID *int64, path, filename string, content io.Reader, metadata json.RawMessage, createdBy *int64, userID int64) (core.Asset, error) {
	if err := runHookBefore(s.hooks, ctx, core.ElementKindAsset, hooks.ActionCreate, 0, path, userID); err != nil {
		return core.Asset{}, err
	}

	ext := filenameExtension(filename)
	stream, _, mimeType, width, height, err := prepareUploadStream(content, ext)
	if err != nil {
		return core.Asset{}, err
	}

	checksum, size, err := s.binary.Save(ctx, stream, ext)
	if err != nil {
		return core.Asset{}, err
	}
	assetType := classifyAsset(mimeType, filename)
	storageKey := storageKeyFor(checksum, ext)

	asset, err := s.assets.Create(ctx, core.NewAsset{
		ParentID:   parentID,
		Filename:   filename,
		Path:       path,
		Type:       assetType,
		MimeType:   mimeType,
		SizeBytes:  size,
		Checksum:   checksum,
		StorageKey: storageKey,
		Width:      width,
		Height:     height,
		Metadata:   metadata,
		CreatedBy:  createdBy,
	})
	if err != nil {
		return core.Asset{}, err
	}
	if err := s.versions.InsertAssetVersion(ctx, asset.ID, 1, "upload", checksum, storageKey, size, width, height, createdBy, asset.Metadata); err != nil {
		// No remnant: an asset row without its initial version is
		// broken, so remove the just-created row again. The
		// content-addressed blob stays (other assets may share the
		// checksum).
		_ = s.assets.Delete(ctx, asset.ID)
		return core.Asset{}, err
	}
	s.emitEvent(events.Event{Type: events.TypeAssetUploaded, Kind: events.KindAsset, ID: asset.ID})
	runHookAfter(s.hooks, ctx, core.ElementKindAsset, hooks.ActionCreate, asset.ID, asset.Path, userID)
	return asset, nil
}

// UploadSystem stores a site form upload with the system identity in
// the folder path (missing folders are created) under a free
// filename (name-2.pdf, …). The content passes the same checks as a
// studio upload. Assets stay private until a published page uses them.
func (s *AssetService) UploadSystem(ctx context.Context, folderPath, filename string, content io.Reader) (core.Asset, error) {
	if err := validateFilename(filename); err != nil {
		return core.Asset{}, err
	}
	if err := validateUploadExtension(filename); err != nil {
		return core.Asset{}, err
	}
	folder, err := s.ensureSystemFolderPath(ctx, folderPath)
	if err != nil {
		return core.Asset{}, err
	}
	parentID := &folder.ID
	name, path, err := s.freeFilename(ctx, parentID, filename)
	if err != nil {
		return core.Asset{}, err
	}
	return s.storeUpload(ctx, parentID, path, name, content, nil, 0)
}

// ensureSystemFolderPath resolves an absolute asset folder path,
// creating missing levels with the system identity.
func (s *AssetService) ensureSystemFolderPath(ctx context.Context, folderPath string) (core.Asset, error) {
	trimmed := strings.Trim(strings.TrimSpace(folderPath), "/")
	if !strings.HasPrefix(strings.TrimSpace(folderPath), "/") || trimmed == "" {
		return core.Asset{}, fmt.Errorf("%w: asset folder path must be absolute", core.ErrInvalid)
	}
	var parentID *int64
	var current core.Asset
	for _, segment := range strings.Split(trimmed, "/") {
		segment = strings.TrimSpace(segment)
		if segment == "" {
			continue
		}
		if err := validateFilename(segment); err != nil {
			return core.Asset{}, err
		}
		path, err := s.buildPath(ctx, parentID, segment)
		if err != nil {
			return core.Asset{}, err
		}
		existing, err := s.assets.GetByPath(ctx, path)
		if err != nil {
			return core.Asset{}, err
		}
		if existing != nil {
			if existing.Type != core.AssetTypeFolder {
				return core.Asset{}, fmt.Errorf("%w: %q exists and is not a folder", core.ErrConflict, path)
			}
			current = *existing
		} else {
			if err := runHookBefore(s.hooks, ctx, core.ElementKindAsset, hooks.ActionCreate, 0, path, 0); err != nil {
				return core.Asset{}, err
			}
			created, err := s.assets.CreateFolder(ctx, core.NewAsset{ParentID: parentID, Filename: segment, Path: path, Type: core.AssetTypeFolder})
			if err != nil {
				return core.Asset{}, err
			}
			runHookAfter(s.hooks, ctx, core.ElementKindAsset, hooks.ActionCreate, created.ID, created.Path, 0)
			current = created
		}
		id := current.ID
		parentID = &id
	}
	return current, nil
}

// freeFilename appends -2, -3, … until the name is free in the folder.
func (s *AssetService) freeFilename(ctx context.Context, parentID *int64, filename string) (string, string, error) {
	ext := filenameExtension(filename)
	base, suffix := filename, ""
	if ext != "" {
		base, suffix = strings.TrimSuffix(filename, "."+ext), "."+ext
	}
	for attempt := 1; attempt <= 200; attempt++ {
		name := filename
		if attempt > 1 {
			name = fmt.Sprintf("%s-%d%s", base, attempt, suffix)
		}
		path, err := s.buildPath(ctx, parentID, name)
		if err != nil {
			return "", "", err
		}
		existing, err := s.assets.GetByPath(ctx, path)
		if err != nil {
			return "", "", err
		}
		if existing == nil {
			return name, path, nil
		}
	}
	return "", "", fmt.Errorf("%w: no free filename for %s", core.ErrConflict, filename)
}

// UpdateMetadata replaces the metadata of an asset and records a
// metadata version.
func (s *AssetService) UpdateMetadata(ctx context.Context, access core.UserAccess, userID int64, id int64, metadata json.RawMessage) (core.Asset, error) {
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
	if asset.Locked {
		return core.Asset{}, fmt.Errorf("%w: Asset is locked", core.ErrConflict)
	}
	if !json.Valid(metadata) {
		return core.Asset{}, &ValidationError{Message: "The metadata is not valid JSON.", Fields: map[string][]string{"metadata": {"invalid"}}}
	}
	if err := checkLicenseMetadata(metadata); err != nil {
		return core.Asset{}, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindAsset, hooks.ActionSave, id, asset.Path, userID); err != nil {
		return core.Asset{}, err
	}
	updated, err := s.assets.UpdateMetadata(ctx, id, metadata)
	if err != nil {
		return core.Asset{}, err
	}
	if err := s.versions.InsertAssetVersion(ctx, id, s.nextVersion(ctx, id), "metadata", asset.Checksum, asset.StorageKey, asset.SizeBytes, asset.Width, asset.Height, &userID, metadata); err != nil {
		return core.Asset{}, err
	}
	runHookAfter(s.hooks, ctx, core.ElementKindAsset, hooks.ActionSave, id, updated.Path, userID)
	return updated, nil
}

// History returns the version list of an asset, newest first.
func (s *AssetService) History(ctx context.Context, access core.UserAccess, id int64) ([]core.AssetVersion, error) {
	asset, err := s.assets.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if asset == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightView); err != nil {
		return nil, err
	}
	return s.versions.ListAssetVersions(ctx, id)
}

// OpenVersionContent returns the binary of one asset version
// (authenticated preview in the version history; view right).
func (s *AssetService) OpenVersionContent(ctx context.Context, access core.UserAccess, id int64, number int) (core.AssetVersion, io.ReadCloser, error) {
	versions, err := s.History(ctx, access, id)
	if err != nil {
		return core.AssetVersion{}, nil, err
	}
	for _, version := range versions {
		if version.Version == number {
			reader, err := s.binary.Open(ctx, version.StorageKey)
			if err != nil {
				return core.AssetVersion{}, nil, err
			}
			return version, reader, nil
		}
	}
	return core.AssetVersion{}, nil, core.ErrNotFound
}

// RestoreVersion makes an old asset version the current one by
// writing its bytes as a NEW version (history stays intact, the
// restore itself can be undone). Requires the save right; locked
// assets refuse.
func (s *AssetService) RestoreVersion(ctx context.Context, access core.UserAccess, userID int64, id int64, number int) (core.Asset, error) {
	asset, err := s.Get(ctx, access, id)
	if err != nil {
		return core.Asset{}, err
	}
	if asset == nil {
		return core.Asset{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightSave); err != nil {
		return core.Asset{}, err
	}
	if asset.Locked {
		return core.Asset{}, fmt.Errorf("%w: Asset is locked", core.ErrConflict)
	}
	version, reader, err := s.OpenVersionContent(ctx, access, id, number)
	if err != nil {
		return core.Asset{}, err
	}
	defer func() { _ = reader.Close() }()
	ext := ""
	if idx := strings.LastIndex(asset.Filename, "."); idx >= 0 {
		ext = asset.Filename[idx:]
	}
	checksum, size, err := s.binary.Save(ctx, reader, ext)
	if err != nil {
		return core.Asset{}, err
	}
	storageKey := storageKeyFor(checksum, ext)
	updated, err := s.assets.UpdateFile(ctx, id, checksum, storageKey, size, version.Width, version.Height)
	if err != nil {
		return core.Asset{}, err
	}
	if err := s.versions.InsertAssetVersion(ctx, id, s.nextVersion(ctx, id), "restore", checksum, storageKey, size, version.Width, version.Height, &userID, asset.Metadata); err != nil {
		return core.Asset{}, err
	}
	s.clearRenditions(ctx, id)
	return updated, nil
}

// Rename changes the filename and path of an asset; locked assets
// refuse renames.
// sameParentID reports whether two optional parent references denote
// the same parent (both root, or both the same id).
func sameParentID(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (s *AssetService) Rename(ctx context.Context, access core.UserAccess, id int64, newFilename string) (core.Asset, error) {
	asset, err := s.assets.Get(ctx, id)
	if err != nil {
		return core.Asset{}, err
	}
	if asset == nil {
		return core.Asset{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightRename); err != nil {
		return core.Asset{}, err
	}
	// A rename changes the path, so require view on the source too: an
	// asset the caller cannot see must not become readable under a new
	// name that falls under a grant they do hold.
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightView); err != nil {
		return core.Asset{}, err
	}
	if asset.Locked {
		return core.Asset{}, fmt.Errorf("%w: Asset is locked", core.ErrConflict)
	}
	if err := validateFilename(newFilename); err != nil {
		return core.Asset{}, err
	}
	// A rename must not turn a file into a type upload refuses.
	if asset.Type != core.AssetTypeFolder {
		if err := validateUploadExtension(newFilename); err != nil {
			return core.Asset{}, err
		}
	} else {
		// A folder rename re-paths every descendant: locked ones refuse
		// (as for move and delete), and a non-admin needs rename and
		// view on each, so a denied or locked subtree cannot be re-pathed
		// under a name the caller holds rights on.
		subtree, err := s.assetSubtree(ctx, *asset)
		if err != nil {
			return core.Asset{}, err
		}
		for _, node := range subtree {
			if node.Locked && node.ID != asset.ID {
				return core.Asset{}, fmt.Errorf("%w: a contained asset is locked", core.ErrConflict)
			}
			if !access.IsAdmin {
				if err := requireRight(access, core.ElementAsset, node.Path, core.RightRename); err != nil {
					return core.Asset{}, err
				}
				if err := requireRight(access, core.ElementAsset, node.Path, core.RightView); err != nil {
					return core.Asset{}, err
				}
			}
		}
	}
	newPath := asset.Path[:len(asset.Path)-len(asset.Filename)] + newFilename
	if existing, err := s.assets.GetByPath(ctx, newPath); err != nil {
		return core.Asset{}, err
	} else if existing != nil && existing.ID != id {
		return core.Asset{}, fmt.Errorf("%w: %s already exists", core.ErrConflict, newPath)
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindAsset, hooks.ActionRename, id, asset.Path, access.UserID); err != nil {
		return core.Asset{}, err
	}
	renamed, err := s.assets.Rename(ctx, id, newFilename, newPath, asset.Path)
	if err == nil {
		s.emitEvent(events.Event{Type: events.TypeAssetRenamed, Kind: events.KindAsset, ID: id})
		runHookAfterData(s.hooks, ctx, core.ElementKindAsset, hooks.ActionRename, id, renamed.Path, access.UserID, movedData(asset.Path, renamed.Path))
	}
	return renamed, err
}

// Move moves an asset below a new parent folder; locked assets refuse
// the move, cycles are refused and the subtree paths update in one
// transaction.
// Reorder writes the sibling order of one parent's children (drag &
// drop sorting in the asset tree / gallery folders): ids in the new
// order get sort_index 0..n in one transaction. Locked assets refuse;
// every id must belong to the parent. Folders stay grouped above
// files (the list queries order folders first, then sort_index), so
// a gallery's image sequence is exactly the dragged order.
func (s *AssetService) Reorder(ctx context.Context, access core.UserAccess, parentID *int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	path := "/"
	if parentID != nil {
		parent, err := s.assets.Get(ctx, *parentID)
		if err != nil {
			return err
		}
		if parent == nil {
			return core.ErrNotFound
		}
		if parent.Type != core.AssetTypeFolder {
			return fmt.Errorf("%w: Target is not suitable for this action", core.ErrConflict)
		}
		path = parent.Path
	}
	if err := requireRight(access, core.ElementAsset, path, core.RightSave); err != nil {
		return err
	}
	for _, id := range ids {
		asset, err := s.assets.Get(ctx, id)
		if err != nil {
			return err
		}
		if asset == nil {
			return core.ErrNotFound
		}
		// The id must be a child of the target parent: otherwise a
		// caller could probe arbitrary ids and read their filename and
		// lock state from the error below.
		if !sameParentID(asset.ParentID, parentID) {
			return fmt.Errorf("%w: Asset does not belong to the target", core.ErrConflict)
		}
		if asset.Locked {
			return fmt.Errorf("%w: Asset %s is locked", core.ErrConflict, asset.Filename)
		}
	}
	return s.assets.Reorder(ctx, parentID, ids)
}

func (s *AssetService) Move(ctx context.Context, access core.UserAccess, id int64, parentID *int64) (core.Asset, error) {
	asset, err := s.assets.Get(ctx, id)
	if err != nil {
		return core.Asset{}, err
	}
	if asset == nil {
		return core.Asset{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightRename); err != nil {
		return core.Asset{}, err
	}
	// A move changes the path, so require view on the source too: an
	// asset the caller cannot see must not become readable at its new
	// place (the folder branch below checks each descendant likewise).
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightView); err != nil {
		return core.Asset{}, err
	}
	if asset.Locked {
		return core.Asset{}, fmt.Errorf("%w: Asset is locked", core.ErrConflict)
	}

	var parent *core.Asset
	if parentID != nil {
		parent, err = s.assets.Get(ctx, *parentID)
		if err != nil {
			return core.Asset{}, err
		}
		if parent == nil {
			return core.Asset{}, core.ErrNotFound
		}
		if parent.Type != core.AssetTypeFolder {
			return core.Asset{}, fmt.Errorf("%w: Target is not suitable for this action", core.ErrConflict)
		}
		if strings.HasPrefix(parent.Path+"/", asset.Path+"/") {
			return core.Asset{}, fmt.Errorf("%w: Target is below the source", core.ErrConflict)
		}
	}
	var newPath string
	if parent != nil {
		newPath = parent.Path + "/" + asset.Filename
	} else if asset.ParentID != nil {
		newPath = "/" + asset.Filename
	} else {
		return *asset, nil
	}
	targetPath := "/"
	if parent != nil {
		targetPath = parent.Path
	}
	if err := requireRight(access, core.ElementAsset, targetPath, core.RightCreate); err != nil {
		return core.Asset{}, err
	}
	if newPath == asset.Path {
		return *asset, nil
	}
	if existing, err := s.assets.GetByPath(ctx, newPath); err != nil {
		return core.Asset{}, err
	} else if existing != nil && existing.ID != id {
		return core.Asset{}, fmt.Errorf("%w: Destination is already occupied", core.ErrConflict)
	}
	// Every descendant changes its path: rename and view rights are
	// needed on each (a denied subtree must not become readable at
	// its new place), locked descendants refuse like delete.
	if asset.Type == core.AssetTypeFolder {
		subtree, err := s.assetSubtree(ctx, *asset)
		if err != nil {
			return core.Asset{}, err
		}
		for _, node := range subtree {
			if err := requireRight(access, core.ElementAsset, node.Path, core.RightRename); err != nil {
				return core.Asset{}, err
			}
			if err := requireRight(access, core.ElementAsset, node.Path, core.RightView); err != nil {
				return core.Asset{}, err
			}
			if node.Locked && node.ID != asset.ID {
				return core.Asset{}, fmt.Errorf("%w: a contained asset is locked", core.ErrConflict)
			}
		}
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindAsset, hooks.ActionMove, id, asset.Path, access.UserID); err != nil {
		return core.Asset{}, err
	}
	if err := s.assets.MoveAsset(ctx, id, parentID, newPath, asset.Path); err != nil {
		return core.Asset{}, err
	}
	moved, err := s.assets.Get(ctx, id)
	if err != nil {
		return core.Asset{}, err
	}
	if moved == nil {
		return core.Asset{}, core.ErrNotFound
	}
	s.emitEvent(events.Event{Type: events.TypeAssetMoved, Kind: events.KindAsset, ID: id})
	runHookAfterData(s.hooks, ctx, core.ElementKindAsset, hooks.ActionMove, id, moved.Path, access.UserID, movedData(asset.Path, moved.Path))
	return *moved, nil
}

// SetLocked toggles the write protection of an asset; locked assets
// refuse metadata updates and renames.
func (s *AssetService) SetLocked(ctx context.Context, access core.UserAccess, id int64, locked bool) (core.Asset, error) {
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
	return s.assets.SetLocked(ctx, id, locked)
}

// SetLockedSubtree locks (or unlocks) an asset and everything below it
// ("lock and propagate to children"). The caller needs the save right
// on every affected node; the first node without it fails the whole
// operation before anything changes.
func (s *AssetService) SetLockedSubtree(ctx context.Context, access core.UserAccess, id int64, locked bool) (int, error) {
	root, err := s.assets.Get(ctx, id)
	if err != nil {
		return 0, err
	}
	if root == nil {
		return 0, core.ErrNotFound
	}
	subtree, err := s.assetSubtree(ctx, *root)
	if err != nil {
		return 0, err
	}
	for i := range subtree {
		if err := requireRight(access, core.ElementAsset, subtree[i].Path, core.RightSave); err != nil {
			return 0, err
		}
	}
	count := 0
	for i := range subtree {
		if subtree[i].Locked == locked {
			continue
		}
		if _, err := s.assets.SetLocked(ctx, subtree[i].ID, locked); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

// Delete removes an asset together with its whole subtree; the
// content stays in the storage until the garbage collection finds
// no references. Referenced documents and objects are never deleted
// with it; external references to elements inside the subtree are
// refused by the dependency guard in the admin layer.
func (s *AssetService) Delete(ctx context.Context, access core.UserAccess, id int64) error {
	root, err := s.assets.Get(ctx, id)
	if err != nil {
		return err
	}
	if root == nil {
		return core.ErrNotFound
	}
	subtree, err := s.assetSubtree(ctx, *root)
	if err != nil {
		return err
	}
	for i := range subtree {
		if err := requireRight(access, core.ElementAsset, subtree[i].Path, core.RightDelete); err != nil {
			return err
		}
	}
	// Locked assets are write-protected: neither they nor a folder
	// holding one can be deleted (unlock first, or unlock the subtree).
	for i := range subtree {
		if subtree[i].Locked {
			return fmt.Errorf("%w: Asset is locked: %s", core.ErrConflict, subtree[i].Path)
		}
	}
	ids := make([]int64, len(subtree))
	for i := range subtree {
		ids[i] = subtree[i].ID
	}
	if err := s.assets.CheckEditors(ctx, ids, access.UserID); err != nil {
		return err
	}
	for i := range subtree {
		if err := runHookBefore(s.hooks, ctx, core.ElementKindAsset, hooks.ActionDelete, subtree[i].ID, subtree[i].Path, access.UserID); err != nil {
			return err
		}
	}
	for i := range subtree {
		s.recycleSnapshot(ctx, &subtree[i], access.UserID)
	}
	if err := s.assets.DeleteSubtree(ctx, ids); err != nil {
		return err
	}
	for i := range subtree {
		s.cleanupExtras(ctx, subtree[i].ID)
		s.removeDerived(ctx, subtree[i])
	}
	for i := range subtree {
		s.emitEvent(events.Event{Type: events.TypeAssetDeleted, Kind: events.KindAsset, ID: subtree[i].ID})
		runHookAfter(s.hooks, ctx, core.ElementKindAsset, hooks.ActionDelete, subtree[i].ID, subtree[i].Path, access.UserID)
	}
	return nil
}

// ClearThumbnails deletes the generated preview images of an asset
// (image thumbnail cache, or video renditions + posters) so they
// regenerate from the current file on the next request. Needs the
// save right; folders and other types have no thumbnails.
func (s *AssetService) ClearThumbnails(ctx context.Context, access core.UserAccess, id int64) error {
	asset, err := s.Get(ctx, access, id)
	if err != nil {
		return err
	}
	if asset == nil {
		return core.ErrNotFound
	}
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightSave); err != nil {
		return err
	}
	switch asset.Type {
	case core.AssetTypeImage:
		return s.binary.DeletePrefix(ctx, fmt.Sprintf("thumbs/%d/", id))
	case core.AssetTypeVideo:
		s.clearRenditions(ctx, id)
		return s.binary.DeletePrefix(ctx, fmt.Sprintf("video-thumbs/%d/", id))
	default:
		return fmt.Errorf("%w: only images and videos have preview images", core.ErrConflict)
	}
}

// ShareAsset sends inbox notifications about an asset to the named
// users (editor-style "share via notification"). The caller needs
// the view right on the asset (enforced by Get); recipients still
// need their own rights to open it. Unknown usernames are reported
// as missing instead of failing the whole share.
func (s *AssetService) ShareAsset(ctx context.Context, access core.UserAccess, assetID int64, usernames []string, message string) (sent int, missing []string, err error) {
	if s.notifier == nil || s.userLookup == nil {
		return 0, nil, fmt.Errorf("sharing unavailable")
	}
	asset, err := s.Get(ctx, access, assetID)
	if err != nil {
		return 0, nil, err
	}
	if asset == nil {
		return 0, nil, core.ErrNotFound
	}
	// Bounded: one call must not probe (or notify) arbitrarily many
	// accounts.
	if len(usernames) > 50 {
		return 0, nil, fmt.Errorf("%w: at most 50 recipients", core.ErrInvalid)
	}
	body := asset.Path
	if trimmed := strings.TrimSpace(message); trimmed != "" {
		if runes := []rune(trimmed); len(runes) > 2000 {
			trimmed = string(runes[:2000])
		}
		body += "\n\n" + trimmed
	}
	for _, username := range usernames {
		username = strings.TrimSpace(username)
		if username == "" {
			continue
		}
		user, lookupErr := s.userLookup.FindByUsername(ctx, username)
		if lookupErr != nil || user == nil {
			missing = append(missing, username)
			continue
		}
		if user.ID == access.UserID {
			continue
		}
		if _, notifyErr := s.notifier.Notify(ctx, user.ID, asset.Filename, body, "asset_shared"); notifyErr != nil {
			return sent, missing, notifyErr
		}
		sent++
	}
	return sent, missing, nil
}

// Copy duplicates an asset (including the whole subtree below a
// folder) under targetParentID (nil = root). File content is copied
// through the binary store under a fresh storage key (content-
// addressed, so identical bytes share the key); the copy starts
// with one fresh version of kind "copy" and unlocked. Filename
// collisions get a numeric suffix before the extension.
func (s *AssetService) Copy(ctx context.Context, access core.UserAccess, userID, sourceID int64, targetParentID *int64) (core.Asset, error) {
	source, err := s.assets.Get(ctx, sourceID)
	if err != nil {
		return core.Asset{}, err
	}
	if source == nil {
		return core.Asset{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementAsset, source.Path, core.RightView); err != nil {
		return core.Asset{}, err
	}
	if !access.HasPermission(PermissionAssetsUpload) {
		return core.Asset{}, core.ErrForbidden
	}
	targetParentPath := "/"
	if targetParentID != nil {
		parent, err := s.assets.Get(ctx, *targetParentID)
		if err != nil {
			return core.Asset{}, err
		}
		if parent == nil {
			return core.Asset{}, core.ErrNotFound
		}
		targetParentPath = parent.Path
	}
	if err := requireRight(access, core.ElementAsset, targetParentPath, core.RightCreate); err != nil {
		return core.Asset{}, err
	}
	subtree, err := s.assetSubtree(ctx, *source)
	if err != nil {
		return core.Asset{}, err
	}
	// Subtree is deepest-first; the root is last and starts the copy.
	copied := make(map[int64]int64, len(subtree))
	var rootCopy core.Asset
	for i := len(subtree) - 1; i >= 0; i-- {
		node := subtree[i]
		if err := requireRight(access, core.ElementAsset, node.Path, core.RightView); err != nil {
			return core.Asset{}, err
		}
		parentID := targetParentID
		if node.ID != source.ID {
			newParentID := copied[*node.ParentID]
			parentID = &newParentID
		}
		// Cycle guard for the root copy: the target must not sit
		// inside the source subtree.
		if node.ID == source.ID && targetParentID != nil {
			if parent, err := s.assets.Get(ctx, *targetParentID); err != nil {
				return core.Asset{}, err
			} else if parent != nil && (parent.ID == source.ID || strings.HasPrefix(parent.Path+"/", source.Path+"/")) {
				return core.Asset{}, fmt.Errorf("%w: Target is within its own subtree", core.ErrConflict)
			}
		}
		filename, err := s.uniqueAssetFilename(ctx, parentID, node.Filename)
		if err != nil {
			return core.Asset{}, err
		}
		if node.Type == core.AssetTypeFolder {
			created, err := s.CreateFolder(ctx, access, userID, parentID, filename)
			if err != nil {
				return core.Asset{}, err
			}
			copied[node.ID] = created.ID
			if node.ID == source.ID {
				rootCopy = created
			}
			continue
		}
		reader, err := s.binary.Open(ctx, node.StorageKey)
		if err != nil {
			return core.Asset{}, fmt.Errorf("storage content missing for %s: %w", node.StorageKey, err)
		}
		checksum, size, err := s.binary.Save(ctx, reader, filenameExtension(filename))
		_ = reader.Close()
		if err != nil {
			return core.Asset{}, err
		}
		storageKey := storageKeyFor(checksum, filenameExtension(filename))
		// The stored path must point at the NEW parent, not the
		// source subtree: resolve it from the just-created parent
		// row (or the target parent for the copy root).
		parentPath := "/"
		if parentID != nil {
			parent, err := s.assets.Get(ctx, *parentID)
			if err != nil {
				return core.Asset{}, err
			}
			if parent == nil {
				return core.Asset{}, core.ErrNotFound
			}
			parentPath = parent.Path
		}
		createdBy := userID
		created, err := s.assets.Create(ctx, core.NewAsset{
			ParentID:   parentID,
			Filename:   filename,
			Path:       joinAssetPath(parentPath, filename),
			Type:       node.Type,
			MimeType:   node.MimeType,
			SizeBytes:  size,
			Checksum:   checksum,
			StorageKey: storageKey,
			Width:      node.Width,
			Height:     node.Height,
			Metadata:   node.Metadata,
			CreatedBy:  &createdBy,
		})
		if err != nil {
			return core.Asset{}, err
		}
		if err := s.versions.InsertAssetVersion(ctx, created.ID, 1, "upload", checksum, storageKey, size, node.Width, node.Height, &createdBy, node.Metadata); err != nil {
			return core.Asset{}, err
		}
		s.emitEvent(events.Event{Type: events.TypeAssetUploaded, Kind: events.KindAsset, ID: created.ID})
		copied[node.ID] = created.ID
		if node.ID == source.ID {
			rootCopy = created
		}
	}
	final, err := s.assets.Get(ctx, rootCopy.ID)
	if err != nil || final == nil {
		return rootCopy, err
	}
	return *final, nil
}

// joinAssetPath builds the stored path for a copied asset: the
// parent path prefix plus the (possibly suffixed) filename.
func joinAssetPath(parentPath, filename string) string {
	if parentPath == "/" || parentPath == "" {
		return "/" + filename
	}
	return parentPath + "/" + filename
}

// uniqueAssetFilename returns filename, or name-2.ext, name-3.ext ...
// while a sibling asset already uses it.
func (s *AssetService) uniqueAssetFilename(ctx context.Context, parentID *int64, filename string) (string, error) {
	ext := filenameExtension(filename)
	stem := strings.TrimSuffix(filename, "."+ext)
	for suffix := 1; ; suffix++ {
		candidate := filename
		if suffix > 1 {
			if ext != "" {
				candidate = fmt.Sprintf("%s-%d.%s", stem, suffix, ext)
			} else {
				candidate = fmt.Sprintf("%s-%d", stem, suffix)
			}
		}
		path, err := s.buildPath(ctx, parentID, candidate)
		if err != nil {
			return "", err
		}
		existing, err := s.assets.GetByPath(ctx, path)
		if err != nil {
			return "", err
		}
		if existing == nil {
			return candidate, nil
		}
		if suffix > 100 {
			return "", fmt.Errorf("%w: no free file name under %s", core.ErrConflict, path)
		}
	}
}

// assetSubtree returns root plus all descendants, descendants first
// (deepest first) so parents never outlive their children.
func (s *AssetService) assetSubtree(ctx context.Context, root core.Asset) ([]core.Asset, error) {
	var out []core.Asset
	var walk func(parent core.Asset) error
	walk = func(parent core.Asset) error {
		children, err := s.assets.ListChildren(ctx, parent.ID)
		if err != nil {
			return err
		}
		for i := range children {
			if err := walk(children[i]); err != nil {
				return err
			}
		}
		out = append(out, parent)
		return nil
	}
	if err := walk(root); err != nil {
		return nil, err
	}
	return out, nil
}

// Search finds assets by filename or path (view-filtered).
func (s *AssetService) Search(ctx context.Context, access core.UserAccess, term string) ([]core.Asset, error) {
	if term == "" {
		return nil, nil
	}
	return visibleMatches(ctx, func(limit, offset int32) ([]core.Asset, error) {
		return s.assets.Search(ctx, term, limit, offset)
	}, func(asset core.Asset) bool {
		return access.Allows(core.ElementAsset, asset.Path, core.RightView)
	})
}

func (s *AssetService) nextVersion(ctx context.Context, id int64) int {
	history, err := s.versions.ListAssetVersions(ctx, id)
	if err != nil || len(history) == 0 {
		return 1
	}
	return history[0].Version + 1
}

func (s *AssetService) buildPath(ctx context.Context, parentID *int64, filename string) (string, error) {
	if parentID == nil {
		return "/" + filename, nil
	}
	parent, err := s.assets.Get(ctx, *parentID)
	if err != nil {
		return "", err
	}
	if parent == nil {
		return "", core.ErrNotFound
	}
	if parent.Type != core.AssetTypeFolder {
		return "", fmt.Errorf("%w: Files can only be placed in folders", core.ErrConflict)
	}
	return parent.Path + "/" + filename, nil
}

// parentPathOfAsset maps the parent selection to the checked path.
func parentPathOfAsset(parentID *int64, path string) string {
	if parentID == nil {
		return "/"
	}
	// The path already contains the parent prefix plus the new segment.
	if index := strings.LastIndex(path, "/"); index > 0 {
		return path[:index]
	}
	return "/"
}

// validateFilename requires a non-empty filename without path separators.
func validateFilename(filename string) error {
	if strings.IndexFunc(filename, unicode.IsControl) >= 0 || strings.TrimRight(filename, " .") != filename {
		return &ValidationError{Message: "Invalid file name.", Fields: map[string][]string{"filename": {"invalid"}}}
	}
	if filename == "" || len(filename) > 255 {
		return &ValidationError{Message: "The file name must be 1 to 255 characters long.", Fields: map[string][]string{"filename": {"invalid"}}}
	}
	if strings.ContainsAny(filename, "/\\") || strings.Contains(filename, "..") {
		return &ValidationError{Message: "The file name must not contain path separators.", Fields: map[string][]string{"filename": {"invalid"}}}
	}
	return nil
}

// blockedUploadExtensions lists filename extensions that can carry code
// executed on the server or in the browser (ARCHITECTURE.md §13: SVG
// needs sanitization, scripts and executables are out).
var blockedUploadExtensions = map[string]bool{
	"php": true, "phtml": true, "php5": true, "php7": true, "phps": true,
	"js": true, "mjs": true, "cjs": true,
	"html": true, "htm": true, "xhtml": true, "shtml": true,
	"sh": true, "bash": true, "zsh": true, "bat": true, "cmd": true, "ps1": true, "psm1": true,
	"exe": true, "dll": true, "so": true, "bin": true, "com": true, "msi": true, "scr": true,
	"py": true, "pyc": true, "pl": true, "rb": true, "cgi": true,
	"jsp": true, "jspx": true, "asp": true, "aspx": true, "cshtml": true,
	"ts": true, "vbs": true, "vbe": true, "wsf": true, "wsh": true, "jar": true, "apk": true,
}

// validateUploadExtension refuses uploads that could carry code.
func validateUploadExtension(filename string) error {
	ext := strings.ToLower(strings.TrimPrefix(filenameExtension(filename), "."))
	if ext == "" {
		return nil
	}
	if blockedUploadExtensions[ext] {
		return &ValidationError{
			Message: "Files with executable content (.php, .js, .html, …) must not be uploaded.",
			Fields:  map[string][]string{"file": {"blocked_extension"}},
		}
	}
	// Double extensions (file.php.txt, file.txt.php) must not smuggle
	// a blocked type past the final suffix check: any blocked segment
	// anywhere in the name refuses the upload.
	for _, segment := range strings.Split(strings.ToLower(filename), ".") {
		if blockedUploadExtensions[segment] {
			return &ValidationError{
				Message: "Files with executable content (.php, .js, .html, …) must not be uploaded.",
				Fields:  map[string][]string{"file": {"blocked_extension"}},
			}
		}
	}
	return nil
}

// validateUploadContent refuses uploads whose bytes look like code or
// markup, regardless of the filename: native executables (MZ/ELF/
// Mach-O/zip-jar magic), shebang scripts, server-page markers
// (ASP/JSP/PHP) and HTML documents. Runs on the buffered upload
// before anything is stored; SVG is sanitized separately before this
// check in the upload path and is exempt only when already clean.
func validateUploadContent(buffered []byte, mimeType string) error {
	blocked := func() error {
		return &ValidationError{
			Message: "Files with executable content must not be uploaded.",
			Fields:  map[string][]string{"file": {"blocked_content"}},
		}
	}
	if len(buffered) >= 2 && buffered[0] == 'M' && buffered[1] == 'Z' {
		return blocked()
	}
	if len(buffered) >= 4 && buffered[0] == 0x7f && buffered[1] == 'E' && buffered[2] == 'L' && buffered[3] == 'F' {
		return blocked()
	}
	if len(buffered) >= 4 {
		magic := buffered[:4]
		// Mach-O 32/64-bit, both byte orders.
		if (magic[0] == 0xfe && magic[1] == 0xed && magic[2] == 0xfa && (magic[3] == 0xce || magic[3] == 0xcf)) ||
			(magic[3] == 0xfe && magic[2] == 0xed && magic[1] == 0xfa && (magic[0] == 0xce || magic[0] == 0xcf)) {
			return blocked()
		}
		// ZIP containers (jar/apk are zip-based, office macro files
		// too): only genuine Office Open XML documents pass, checked
		// by their specific MIME type; generic zip / jar / apk payloads
		// are refused regardless of the filename.
		if magic[0] == 'P' && magic[1] == 'K' && magic[2] == 3 && magic[3] == 4 {
			switch mimeType {
			case "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
				"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
				"application/vnd.openxmlformats-officedocument.presentationml.presentation":
				// allowed below
			default:
				return blocked()
			}
		}
	}
	head := buffered
	if len(head) > 8192 {
		head = head[:8192]
	}
	text := strings.ToLower(string(head))
	trimmed := strings.TrimLeft(string(head), " \t\r\n\ufeff")
	if strings.HasPrefix(trimmed, "#!") {
		return blocked()
	}
	if strings.HasPrefix(mimeType, "text/html") {
		return blocked()
	}
	for _, marker := range []string{"<?php", "<%=", "<%@", "<script", "<html", "<!doctype html", "javascript:"} {
		if strings.Contains(text, marker) {
			return blocked()
		}
	}
	return nil
}

// classifyAsset maps the MIME type to the asset type.
func classifyAsset(mimeType, filename string) string {
	switch {
	case strings.HasPrefix(mimeType, "image/"):
		return core.AssetTypeImage
	case strings.HasPrefix(mimeType, "video/"):
		return core.AssetTypeVideo
	case strings.HasPrefix(mimeType, "audio/"):
		return core.AssetTypeAudio
	case mimeType == "application/pdf":
		return core.AssetTypeDocument
	default:
		ext := strings.ToLower(strings.TrimPrefix(filenameExtension(filename), "."))
		switch ext {
		case "doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "csv":
			return core.AssetTypeDocument
		default:
			return core.AssetTypeOther
		}
	}
}

// filenameExtension returns the lowercase extension without dot.
func filenameExtension(filename string) string {
	index := strings.LastIndex(filename, ".")
	if index < 0 || index == len(filename)-1 {
		return ""
	}
	return filename[index+1:]
}

// storageKeyFor derives the storage key via the storage package so the
// service and the implementation agree on the same key.
func storageKeyFor(checksum, ext string) string {
	return storage.Key(checksum, ext)
}

// RestoreFile recreates a file asset from a recycle bin snapshot: the
// storage keeps the content content-addressed (no GC yet), so the row
// references the same storage key and the first version carries the
// kind "restore".
func (s *AssetService) RestoreFile(ctx context.Context, access core.UserAccess, parentID *int64, snapshot core.Asset) (core.Asset, error) {
	if !access.HasPermission(PermissionAssetsUpload) {
		return core.Asset{}, core.ErrForbidden
	}
	if snapshot.Type != core.AssetTypeImage && snapshot.Type != "document" && snapshot.Type != "video" && snapshot.Type != "audio" && snapshot.Type != "other" {
		return core.Asset{}, fmt.Errorf("%w: Type cannot be restored", core.ErrConflict)
	}
	path, err := s.buildPath(ctx, parentID, snapshot.Filename)
	if err != nil {
		return core.Asset{}, err
	}
	if existing, err := s.assets.GetByPath(ctx, path); err != nil {
		return core.Asset{}, err
	} else if existing != nil {
		return core.Asset{}, fmt.Errorf("%w: %s already exists", core.ErrConflict, path)
	}
	// Content must still exist in the storage.
	if exists, err := s.binary.Open(ctx, snapshot.StorageKey); err != nil {
		return core.Asset{}, fmt.Errorf("storage content missing for %s: %w", snapshot.StorageKey, err)
	} else {
		_ = exists.Close()
	}
	var createdBy *int64
	if access.UserID > 0 {
		createdBy = &access.UserID
	}
	asset, err := s.assets.Create(ctx, core.NewAsset{
		ParentID:   parentID,
		Filename:   snapshot.Filename,
		Path:       path,
		Type:       snapshot.Type,
		MimeType:   snapshot.MimeType,
		SizeBytes:  snapshot.SizeBytes,
		Checksum:   snapshot.Checksum,
		StorageKey: snapshot.StorageKey,
		Width:      snapshot.Width,
		Height:     snapshot.Height,
		Metadata:   snapshot.Metadata,
		CreatedBy:  createdBy,
	})
	if err != nil {
		return core.Asset{}, err
	}
	if err := s.versions.InsertAssetVersion(ctx, asset.ID, 1, "restore", snapshot.Checksum, snapshot.StorageKey, snapshot.SizeBytes, snapshot.Width, snapshot.Height, createdBy, snapshot.Metadata); err != nil {
		return core.Asset{}, err
	}
	return asset, nil
}

// AssetAvailability mirrors Get: true for readable assets, false for
// confirmed misses and no result for denied paths.
func (s *AssetService) AssetAvailability(ctx context.Context, access core.UserAccess, ids []int64) (map[int64]bool, error) {
	results := make(map[int64]bool, len(ids))
	if len(ids) == 0 {
		return results, nil
	}
	paths, err := s.assets.AssetPathsByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		path, exists := paths[id]
		if !exists || access.Allows(core.ElementAsset, path, core.RightView) {
			results[id] = exists
		}
	}
	return results, nil
}
