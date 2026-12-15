package core

// Video thumbnail configuration mirrors the image thumbnail model
// (ReferenceCMS-style) with fewer options: a named config transcodes a
// video into one or more renditions (different widths/formats for
// mobile/tablet/desktop) and extracts a poster frame. Renditions are
// rendered in the background (service jobs) and cached per asset.
type VideoThumbnailConfig struct {
	ID                 int64                    `json:"id"`
	Name               string                   `json:"name"`
	GroupName          string                   `json:"group_name,omitempty"`
	Description        string                   `json:"description,omitempty"`
	Width              int                      `json:"width"`
	Height             int                      `json:"height"`
	Mode               string                   `json:"mode"`
	Format             string                   `json:"format"` // mp4 | webm | auto
	Quality            int                      `json:"quality"`
	HighResolution     float64                  `json:"high_resolution"`
	FrameTime          float64                  `json:"frame_time"`
	PosterFormat       string                   `json:"poster_format"` // jpeg | png | webp | auto
	Responsive         bool                     `json:"responsive"`
	ResponsiveVariants []VideoResponsiveVariant `json:"responsive_variants,omitempty"`
	PreserveColor      bool                     `json:"preserve_color"`
	PreserveMetadata   bool                     `json:"preserve_metadata"`
	CreatedAt          string                   `json:"created_at,omitempty"`
	UpdatedAt          string                   `json:"updated_at,omitempty"`
}

// VideoResponsiveVariant is one media-query breakpoint for video
// renditions, analogous to ThumbnailResponsiveVariant.
type VideoResponsiveVariant struct {
	Media          string   `json:"media"`
	Width          int      `json:"width"`
	Height         int      `json:"height"`
	Format         string   `json:"format,omitempty"`
	Quality        int      `json:"quality,omitempty"`
	HighResolution float64  `json:"high_resolution,omitempty"`
	FrameTime      *float64 `json:"frame_time,omitempty"`
}

const (
	VideoThumbnailModeFocus   = "focus"
	VideoThumbnailModeFit     = "fit"
	VideoThumbnailModeStretch = "stretch"
)

// Video rendition formats.
const (
	VideoFormatMP4  = "mp4"
	VideoFormatWebM = "webm"
	VideoFormatAuto = "auto"
)

// DefaultVideoFrameTime is the poster frame extraction point (seconds)
// used when a config does not set one.
const DefaultVideoFrameTime = 1.0

// VideoRendition is one rendered variant of an asset video under a
// video thumbnail config (stored row).
type VideoRendition struct {
	ID         int64  `json:"id"`
	AssetID    int64  `json:"asset_id"`
	ConfigName string `json:"config_name"`
	Variant    int    `json:"variant"` // -1 = base, >=0 = responsive index
	Media      string `json:"media,omitempty"`
	Format     string `json:"format"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	StorageKey string `json:"storage_key"`
	PosterKey  string `json:"poster_key,omitempty"`
	Checksum   string `json:"checksum"`
	SizeBytes  int64  `json:"size_bytes"`
	Status     string `json:"status"` // queued | rendering | done | error
	Error      string `json:"error,omitempty"`
	CreatedAt  string `json:"created_at,omitempty"`
	UpdatedAt  string `json:"updated_at,omitempty"`
	// Attempts counts render starts (automatic retries stop at the
	// service cap; manual renders reset it via upsert).
	Attempts int `json:"attempts"`
}

// Video rendition status values.
const (
	VideoRenditionQueued    = "queued"
	VideoRenditionRendering = "rendering"
	VideoRenditionDone      = "done"
	VideoRenditionError     = "error"
)
