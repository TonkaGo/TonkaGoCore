package core

// ThumbnailTransform is one step in an image thumbnail pipeline.
type ThumbnailTransform struct {
	// Watermark is the final output step. Size is font pixels or maximum logo width.
	Text     string `json:"text,omitempty"`
	AssetID  int64  `json:"asset_id,omitempty"`
	Size     int    `json:"size,omitempty"`
	Margin   int    `json:"margin,omitempty"`
	Opacity  int    `json:"opacity,omitempty"`
	Position string `json:"position,omitempty"`
	Shadow   bool   `json:"shadow,omitempty"`
	Type     string `json:"type"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
	X        int    `json:"x,omitempty"`
	Y        int    `json:"y,omitempty"`
}
