package core

import (
	"encoding/json"
	"time"
)

// Object types of the object tree (objects.type).
const (
	ObjectTypeFolder = "folder"
	ObjectTypeObject = "object"
)

// Relation target types (relations.target_type).
const (
	RelationTargetObject   = "object"
	RelationTargetAsset    = "asset"
	RelationTargetDocument = "document"
)

// ObjectClass is a parsed-or-stored class definition row. Key is the
// unique immutable identifier; the name is a display label and can be
// changed freely.
type ObjectClass struct {
	ID         int64
	Key        string
	Name       string
	GroupName  string
	Icon       string
	Definition json.RawMessage
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// NewObjectClass holds the fields to create a class.
type NewObjectClass struct {
	Key        string
	Name       string
	GroupName  string
	Icon       string
	Definition json.RawMessage
}

// Object is one node of the object tree.
type Object struct {
	// Tree labels are selected with the nodes, never persisted in versions.
	TreeClassName *string `json:"-"`
	TreeClassKey  *string `json:"-"`
	ID            int64
	ParentID      *int64
	Key           string
	Path          string
	Type          string
	ClassID       *int64
	InheritParent bool
	Published     bool
	Locked        bool
	// ChildCount is the number of direct children; list queries fill
	// it so the studio tree only shows an expand toggle when there
	// is something below (0 for single Get).
	ChildCount int `json:"child_count"`
	Data       json.RawMessage
	SortIndex  int
	CreatedBy  *int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// ObjectInheritanceSnapshot contains one node and its working state and
// class definition, captured in the same database statement.
type ObjectInheritanceSnapshot struct {
	Object          Object
	WorkingSnapshot json.RawMessage
	WorkingVersion  int
	ClassDefinition json.RawMessage
	ClassKey        string
	ClassName       string
}

// ObjectRelationSnapshot contains one ancestor's own references.
type ObjectRelationSnapshot struct {
	ObjectID  int64
	Relations []Relation
}

// Relation is one mirrored relation of the relations table.
type Relation struct {
	FieldName  string
	TargetType string
	TargetID   int64
	Position   int
}

// ObjectVersionCommand carries everything a transactional save needs. The
// store allocates the version number under lock and applies the no-duplicate
// rule for save versions (ARCHITECTURE.md §5.7, rules 1 and 4).
type ObjectVersionCommand struct {
	UserID       int64
	SystemActor  bool
	ObjectID     int64
	Kind         string // save | publish | unpublish
	Data         json.RawMessage
	Published    *bool // publish: true, unpublish: false, save: live untouched
	Note         *string
	RestoredFrom *int
	ContentHash  string
	Relations    []Relation
	// InheritanceExpected is the validated child-to-root chain. Its state
	// must still match under transaction locks before an inherited save.
	InheritanceExpected []ObjectInheritanceSnapshot
	InheritanceLive     []ObjectRelationSnapshot
	InheritanceWorking  []ObjectRelationSnapshot
	// BaseVersion is the version the caller based the change on; -1 skips
	// the optimistic concurrency check (used by create).
	BaseVersion int
	// Version is filled by the store when a new version row is written;
	// for the first version of a new object the caller sets 1.
	Version int
}

// ObjectVersionResult reports what a transactional save did.
type ObjectVersionResult struct {
	// Version is the number of the version this call produced; a skipped
	// duplicate save reports the latest existing number instead.
	Version int
	// SkippedDuplicate is true when the content hash matched the latest
	// save version and no new version row was written (rule 4).
	SkippedDuplicate bool
}

// ObjectSummary is the render-facing shape of one object (template
// listings carry no audit columns).
type ObjectSummary struct {
	Linked    *bool `json:"-"`
	ID        int64
	Key       string
	Path      string
	ClassKey  string
	Published bool
	// InheritParent marks objects that resolve their base values from a
	// parent object (product variants etc.).
	InheritParent bool
	Data          json.RawMessage
	CreatedAt     time.Time
	UpdatedAt     time.Time
	// Completeness holds percent per language (grid only, "" without languages).
	Completeness map[string]int `json:"-"`
}

// ObjectGridFilter describes a studio object grid listing: one class
// (or all), search term, published filter, order and pagination —
// unlike the template listing it also serves unpublished objects.
type ObjectGridFilter struct {
	LinkedIDs []int64 `json:"-"`
	ClassKey  string  // empty = all classes
	Query     string
	Published *bool
	Order     string // "<column> asc|desc", validated in the store
	Page      int
	PerPage   int
	// ParentID scopes the listing to the subtree below one folder
	// (0 = whole tree); ParentPath is resolved by the service.
	ParentID   int64
	ParentPath string
	TagID      int64
	Conditions []GridCondition
}

// ListCondition is one condition of an object listing: a class field
// (or id/key/path) compared with = or LIKE (case-insensitive).
type ListCondition struct {
	Field string
	Like  bool
	Value string
}

// ObjectListFilter describes a template object listing: class plus
// optional conditions, order and pagination.
type ObjectListFilter struct {
	ClassKey string
	ID       *int64
	ParentID *int64
	Path     string
	Fields   []ListCondition
	Order    string // "<field> asc|desc", validated in the store
	Page     int    // 1-based
	PerPage  int    // clamped 1..100 in the service
}

// ObjectListPage is one page of an object listing with pagination
// metadata for the template.
type ObjectListPage struct {
	Items   []ObjectSummary
	Page    int
	PerPage int
	Total   int64
	Pages   int
}
