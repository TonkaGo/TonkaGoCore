package site

import "context"

// Object contains the public data of a published object.
type Object struct {
	ID       int64
	Key      string
	Path     string
	ClassKey string
	Data     map[string]any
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

// NewObject describes an unpublished object created by a protected form.
type NewObject struct {
	ParentID  *int64
	Key       string
	ClassKey  string
	Data      map[string]any
	SortIndex int
}

type ObjectCreator interface {
	Create(context.Context, NewObject) (CreatedObject, error)
}

type CreatedObject struct {
	ID   int64
	Key  string
	Path string
}

// FormObjects reads published objects and creates unpublished system objects.
type FormObjects interface {
	ObjectReader
	ObjectCreator
}
