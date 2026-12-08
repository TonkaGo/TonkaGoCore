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
	ID      int64
	Name    string
	Width   int
	Height  int
	Mode    string
	Format  string // jpeg | png | webp | auto
	Quality int
	// HighResolution scales the target size (1 = 1x, 2 = retina …).
	HighResolution  float64
	Transformations []ThumbnailTransform
}

// ImageEditOperation describes an image edit for the asset editor: an
// optional crop rectangle (source pixels), optional target size and the
// focus point in percent.
type ImageEditOperation struct {
	CropX  int     `json:"crop_x"`
	CropY  int     `json:"crop_y"`
	CropW  int     `json:"crop_w"`
	CropH  int     `json:"crop_h"`
	Width  int     `json:"width"`
	Height int     `json:"height"`
	FocusX float64 `json:"focus_x"`
	FocusY float64 `json:"focus_y"`
}
