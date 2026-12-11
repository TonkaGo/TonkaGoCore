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
