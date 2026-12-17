package core

// Thumbnail modes (thumbnail_configs.mode).
const (
	ThumbnailModeFocus   = "focus"   // crop around the asset focus point
	ThumbnailModeFit     = "fit"     // scale to fit, keep aspect
	ThumbnailModeStretch = "stretch" // stretch to the target size
)

// Thumbnail formats (editor-style): auto picks webp when the encoder
// is available and falls back to jpeg.
const (
	ThumbnailFormatJpeg     = "jpeg"
	ThumbnailFormatPng      = "png"
	ThumbnailFormatWebp     = "webp"
	ThumbnailFormatAuto     = "auto"
	ThumbnailFormatGif      = "gif"
	ThumbnailFormatTiff     = "tiff"
	ThumbnailFormatAvif     = "avif"
	ThumbnailFormatOriginal = "original"
)

// ThumbnailConfig is one configured thumbnail size.
type ThumbnailConfig struct {
	ID          int64
	Name        string
	GroupName   *string
	Description *string
	Width       int
	Height      int
	Mode        string
	Format      string // jpeg | png | webp | auto
	Quality     int
	// HighResolution scales the target size (1 = 1x, 2 = retina …).
	HighResolution    float64
	Transformations   []ThumbnailTransform
	PipelineOnly      *bool
	Responsive        []ThumbnailResponsiveVariant
	PreserveColor     bool
	ForceICC          bool
	PreserveMetadata  bool
	UseCropbox        bool
	PreserveAnimation bool
	Downloadable      bool
	RasterizeSVG      bool
}

// ThumbnailResponsiveVariant defines one media-specific output size and
// optional processing settings that override the base thumbnail.
type ThumbnailResponsiveVariant struct {
	Media   string                      `json:"media"`
	Width   int                         `json:"width"`
	Height  int                         `json:"height"`
	Options *ThumbnailResponsiveOptions `json:"options,omitempty"`
}

// ThumbnailResponsiveOptions contains only settings customized for a
// responsive variant. Empty scalar values inherit from the base thumbnail;
// pointer booleans distinguish an explicit false from an inherited value.
type ThumbnailResponsiveOptions struct {
	Mode              string                `json:"mode,omitempty"`
	Format            string                `json:"format,omitempty"`
	Quality           int                   `json:"quality,omitempty"`
	HighResolution    float64               `json:"high_resolution,omitempty"`
	Transformations   *[]ThumbnailTransform `json:"transformations,omitempty"`
	PreserveColor     *bool                 `json:"preserve_color,omitempty"`
	ForceICC          *bool                 `json:"force_icc,omitempty"`
	PreserveMetadata  *bool                 `json:"preserve_metadata,omitempty"`
	UseCropbox        *bool                 `json:"use_cropbox,omitempty"`
	PreserveAnimation *bool                 `json:"preserve_animation,omitempty"`
	Downloadable      *bool                 `json:"downloadable,omitempty"`
	RasterizeSVG      *bool                 `json:"rasterize_svg,omitempty"`
}

// ImageEditOperation describes an image edit for the asset editor: an
// optional rotation (degrees clockwise, 0/90/180/270), an optional crop
// rectangle (source pixels; applied AFTER rotation, in rotated
// coordinates), optional target size and the focus point in percent.
type ImageEditOperation struct {
	Rotate int     `json:"rotate"`
	CropX  int     `json:"crop_x"`
	CropY  int     `json:"crop_y"`
	CropW  int     `json:"crop_w"`
	CropH  int     `json:"crop_h"`
	Width  int     `json:"width"`
	Height int     `json:"height"`
	FocusX float64 `json:"focus_x"`
	FocusY float64 `json:"focus_y"`
	FlipH  bool    `json:"flip_h"`
	FlipV  bool    `json:"flip_v"`
}
