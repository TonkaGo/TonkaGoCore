package site

import "context"

// Asset is a stored file.
type Asset struct {
	ID       int64
	Path     string
	MimeType string
	// Metadata are the stored fields such as title, alt and copyright.
	// Localized ones are a map by language.
	Metadata map[string]any
}

// CreatedAsset is the result of Assets.Create.
type CreatedAsset struct {
	ID       int64
	Path     string
	MimeType string
	// Updated tells that Update replaced an existing file.
	Updated bool
}

// Assets reads and changes files from a controller (c.Assets) with the
// system identity. In a preview every change is ErrReadOnly. The content
// passes the same checks as studio uploads (detected type, no executable or script
// content, SVG sanitized). Stored assets stay private until a published
// page uses them.
type Assets interface {
	// ByPath returns the file at the path, nil when there is none.
	ByPath(ctx context.Context, path string) (*Asset, error)
	// Create stores a file at the path ("/applications/cv.pdf"). Missing
	// folders are created. Published has no meaning for files.
	Create(ctx context.Context, path string, content []byte, options ...CreateOption) (CreatedAsset, error)
	// Update changes the given metadata fields and keeps all others; nil
	// clears a field. A text for title or alt applies to the language of
	// the page.
	Update(ctx context.Context, id int64, metadata map[string]any) error
	// Replace stores new content of the same kind as a new version.
	Replace(ctx context.Context, id int64, content []byte) error
	// Delete moves a file or an empty folder to the recycle bin. A file
	// that is in use is kept and reported as an error.
	Delete(ctx context.Context, id int64) error
}
