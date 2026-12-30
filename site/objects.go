package site

import "context"

// Object contains the public data of a published object. InheritParent
// marks objects that resolve their base values from a parent object
// (product variants etc.), so listings can hide or group them.
type Object struct {
	ID            int64
	Key           string
	Path          string
	ClassKey      string
	InheritParent bool
	Data          map[string]any
}

type ObjectCondition struct {
	Field string
	Like  bool
	Value string
}

type ObjectFilter struct {
	ClassKey string
	ID       *int64
	ParentID *int64
	Path     string
	Fields   []ObjectCondition
	Order    string
	Page     int
	PerPage  int
}

type ObjectPage struct {
	Items   []Object
	Page    int
	PerPage int
	Total   int64
	Pages   int
}

// ObjectReader only returns published objects.
type ObjectReader interface {
	List(context.Context, ObjectFilter) (ObjectPage, error)
	ByID(context.Context, int64) (*Object, error)
	ByPath(context.Context, string) (*Object, error)
}

// CreatedObject is the result of Objects.Create.
type CreatedObject struct {
	ID   int64
	Key  string
	Path string
	// Updated tells that Update changed an existing object.
	Updated bool
}

// Objects reads and changes objects from a controller (c.Objects). It works
// with the system identity: the controller decides which classes and
// entries it touches; the host validates the values against the class and
// records versions. In a preview every change is ErrReadOnly.
type Objects interface {
	ObjectReader
	// Create creates an object at the path. The last part is its key;
	// missing folders before it are created. A "/" in a value of the
	// visitor would name another folder, so build the path in code.
	Create(ctx context.Context, classKey, path string, data map[string]any, options ...CreateOption) (CreatedObject, error)
	// Update changes the given fields and keeps all others; nil clears a
	// field. A published object keeps its live content until Publish.
	Update(ctx context.Context, id int64, data map[string]any) error
	// Replace writes exactly these values; fields left out are removed.
	Replace(ctx context.Context, id int64, data map[string]any) error
	// Delete moves an object to the recycle bin. An object that others
	// refer to is kept and reported as an error.
	Delete(ctx context.Context, id int64) error
	Publish(ctx context.Context, id int64) error
	Unpublish(ctx context.Context, id int64) error
	// EnsureFolder returns the folder at the path, creating missing levels.
	EnsureFolder(ctx context.Context, path string) (int64, error)
}
