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

// NewObject describes an object created by a protected form. Without
// Published the object stays unpublished (system default); with
// Published it goes live right after creation.
type NewObject struct {
	ParentID  *int64
	Key       string
	ClassKey  string
	Data      map[string]any
	SortIndex int
	Published bool
}

type ObjectCreator interface {
	Create(context.Context, NewObject) (CreatedObject, error)
}

type CreatedObject struct {
	ID   int64
	Key  string
	Path string
}

// FormObjects gives a protected form full object management with the
// system identity: read published objects, create (optionally
// published), manage folders and keys, publish and unpublish, update
// validated data and delete (to the recycle bin). The controller
// decides which classes and entries it touches; the host enforces
// validation and system attribution.
type FormObjects interface {
	ObjectReader
	ObjectCreator
	EnsureFolder(ctx context.Context, path string) (int64, error)
	UniqueKey(ctx context.Context, parentID *int64, base string) (string, error)
	Publish(ctx context.Context, id int64) error
	Unpublish(ctx context.Context, id int64) error
	Update(ctx context.Context, id int64, data map[string]any) error
	Delete(ctx context.Context, id int64) error
}

// WorkingObjectReader is implemented by the FormObjects of the host. It
// returns the stored working data of an object (drafts included, localized
// fields with all languages), the base for writing some of its fields.
type WorkingObjectReader interface {
	WorkingData(ctx context.Context, id int64) (map[string]any, error)
}
