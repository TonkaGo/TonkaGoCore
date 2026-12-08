package core

// ThumbnailTransform is one step in an image thumbnail pipeline.
type ThumbnailTransform struct {
	Type   string `json:"type"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
	X      int    `json:"x,omitempty"`
	Y      int    `json:"y,omitempty"`
}
