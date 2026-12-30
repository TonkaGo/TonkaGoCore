package site

import "context"

// StoredDocument is a page or another document of the tree, published or
// not.
type StoredDocument struct {
	ID        int64
	Path      string
	Type      string
	Template  string
	Language  string
	Published bool
}

// CreatedDocument is the result of Documents.Create.
type CreatedDocument struct {
	ID   int64
	Key  string
	Path string
	// Updated tells that Update changed an existing page.
	Updated bool
}

// HTML is formatted text for a WYSIWYG editable. It is sanitized before it
// is stored.
type HTML string

// Editable is the content of an editable that is neither plain nor
// formatted text, with its type and stored data.
type Editable struct {
	Type string
	Data map[string]any
}

// Documents reads and changes pages from a controller (c.Documents) with
// the system identity: the controller decides which pages it touches. In a
// preview every change is ErrReadOnly. Create and Update accept these
// fields:
//
//	seo_title, seo_description, nav_name, nav_title   text
//	nav_hidden                                        bool
//	editables                                         map[string]any by name
//
// An editable is a string (plain text), HTML (formatted text), an Editable,
// or nil to remove it.
type Documents interface {
	// ByPath returns the document at the path, nil when there is none.
	ByPath(ctx context.Context, path string) (*StoredDocument, error)
	// Create creates a page with a template of the theme. The last part of
	// the path is its key, the page or folder before it has to exist.
	Create(ctx context.Context, template, path string, data map[string]any, options ...CreateOption) (CreatedDocument, error)
	// Update changes the given fields and keeps all others. Editables of a
	// published page go live with Publish; the other fields have no draft
	// and apply at once.
	Update(ctx context.Context, id int64, data map[string]any) error
	// Delete moves a page to the recycle bin. A page with subpages or one
	// that others refer to is kept and reported as an error.
	Delete(ctx context.Context, id int64) error
	Publish(ctx context.Context, id int64) error
	Unpublish(ctx context.Context, id int64) error
}
