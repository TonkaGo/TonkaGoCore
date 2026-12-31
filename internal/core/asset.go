package core

import "encoding/json"

// Asset types (assets.type).
const (
	AssetTypeFolder   = "folder"
	AssetTypeImage    = "image"
	AssetTypeDocument = "document"
	AssetTypeVideo    = "video"
	AssetTypeAudio    = "audio"
	AssetTypeOther    = "other"
)

// Asset is one node of the asset tree.
type Asset struct {
	ID         int64
	ParentID   *int64
	Filename   string
	Path       string
	Type       string
	MimeType   string
	SizeBytes  int64
	Checksum   string
	StorageKey string
	Width      *int32
	Height     *int32
	Locked     bool
	// SortIndex is the free drag & drop position among siblings
	// (folders are still grouped first by the list queries).
	SortIndex int32
	// ChildCount is the number of direct children; list queries fill
	// it so the studio tree only shows an expand toggle when there
	// is something below (0 for single Get).
	ChildCount int `json:"child_count"`
	Metadata   json.RawMessage
	CreatedBy  *int64
	CreatedAt  string
	UpdatedAt  string
	// Usage is filled by the studio grid only (nil elsewhere).
	Usage *AssetUsage `json:"-"`
}

// AssetUsage is the storage footprint of an asset; for a folder the sum
// of everything below it that the caller may view.
type AssetUsage struct {
	Linked *bool `json:"-"`
	// SizeBytes is the current file content.
	SizeBytes int64
	// VersionCount is the number of stored versions.
	VersionCount int
	// StorageBytes is everything kept for it: all versions, video
	// renditions and cached thumbnails.
	StorageBytes int64
}

// LicenseNotice is one licence end to announce. Stage is "soon" or
// "expired", Until the last valid day (YYYY-MM-DD).
type LicenseNotice struct {
	AssetID   int64
	Path      string
	CreatedBy *int64
	Stage     string
	Until     string
}

// AssetStat is the raw per-asset storage figure the usage is built from.
type AssetStat struct {
	ID             int64
	Path           string
	Type           string
	SizeBytes      int64
	VersionsSize   int64
	VersionCount   int
	RenditionsSize int64
}

// AssetVersion is one version of an asset (asset_versions table, §5.7).
type AssetVersion struct {
	ID         int64
	AssetID    int64
	Version    int
	Kind       string
	UserID     *int64
	StorageKey string
	Checksum   string
	SizeBytes  int64
	Width      *int32
	Height     *int32
	Metadata   json.RawMessage
	CreatedAt  string
}

// Original reports whether the version is a file that somebody uploaded, the
// first one or a later replacement. Every edit saves the picture again, so only
// these have the full quality: the cleanup keeps them, and deleting one by hand
// needs a confirmation. The first version of a restored asset counts too.
func (v AssetVersion) Original() bool {
	return v.Version == 1 || v.Kind == "upload" || v.Kind == "replace"
}

// NewAsset holds the fields to store an asset row.
type NewAsset struct {
	ParentID   *int64
	Filename   string
	Path       string
	Type       string
	MimeType   string
	SizeBytes  int64
	Checksum   string
	StorageKey string
	Width      *int32
	Height     *int32
	Metadata   json.RawMessage
	CreatedBy  *int64
}
