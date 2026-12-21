package core

// Recycle bin + dependencies (editor style, §5.9): deleted elements
// land as JSON snapshots in the recycle bin and can be restored to
// their original path; dependencies describe requires/required-by
// edges between elements.

import (
	"context"
	"encoding/json"
	"time"
)

// RecycleBinEntry is one deleted element (payload carries the full
// row of the tree table).
type RecycleBinEntry struct {
	ID          int64           `json:"id"`
	ElementKind string          `json:"element_kind"`
	ElementID   int64           `json:"element_id"`
	Path        string          `json:"path"`
	KeyName     string          `json:"key_name"`
	ElementType string          `json:"element_type"`
	DeletedBy   string          `json:"deleted_by,omitempty"`
	DeletedAt   time.Time       `json:"deleted_at"`
	Payload     json.RawMessage `json:"-"`
}

// NewRecycleBinEntry is the insert payload written by the element
// services before the tree row is removed.
type NewRecycleBinEntry struct {
	ElementKind string
	ElementID   int64
	Path        string
	KeyName     string
	ElementType string
	Payload     json.RawMessage
	DeletedBy   int64
}

// DependencyEdge is one requires/required-by relation.
type DependencyEdge struct {
	Kind       string `json:"kind"` // requires | required_by
	TargetKind string `json:"target_kind"`
	TargetID   int64  `json:"target_id"`
	TargetPath string `json:"target_path,omitempty"`
	FieldName  string `json:"field_name,omitempty"`
}

// DocumentSnapshot keeps the original flat document fields for older entries.
type DocumentSnapshot struct {
	Document
	BoundaryID     *int64
	ContentVersion int
	Editables      []DocumentEditable
	Properties     []ElementProperty
}

// Restore scope is internal to the administrator's restore call. Nested
// hook writes for other elements must still allocate fresh identities.
type restoreKey struct{}
type restoreScope struct {
	binID      int64
	kind, path string
}

func WithRecycleRestore(ctx context.Context, entry RecycleBinEntry) context.Context {
	return context.WithValue(ctx, restoreKey{}, restoreScope{entry.ID, entry.ElementKind, entry.Path})
}

func RestoreBinID(ctx context.Context, kind, path string) int64 {
	scope, ok := ctx.Value(restoreKey{}).(restoreScope)
	if ok && scope.kind == kind && scope.path == path {
		return scope.binID
	}
	return 0
}
