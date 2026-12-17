package site

import "context"

// AssetUpload is one file a form action stores as asset.
type AssetUpload struct {
	// Folder is the asset folder path ("/Formulare/Bewerbungen");
	// missing folders are created.
	Folder   string
	Filename string
	Data     []byte
}

// CreatedAsset is a stored upload.
type CreatedAsset struct {
	ID       int64
	Path     string
	MimeType string
}

// FormAssets stores uploads as assets with the system identity (form
// actions only: they run after CSRF, rate limit and bot checks). The
// content passes the same checks as studio uploads (detected type,
// no executable or script content, SVG sanitized); an existing
// filename gets a numeric suffix. Stored assets stay private until a
// published page uses them.
type FormAssets interface {
	Upload(ctx context.Context, upload AssetUpload) (CreatedAsset, error)
}
