package core

import "encoding/json"

// Operators of a grid condition.
const (
	GridOpContains  = "contains"
	GridOpEquals    = "equals"
	GridOpNotEquals = "not_equals"
	GridOpMin       = "min"
	GridOpMax       = "max"
	GridOpEmpty     = "empty"
	GridOpNotEmpty  = "not_empty"
)

// Value kinds of a grid condition; the service derives them from the
// class field, never from the request.
const (
	GridKindText   = "text"
	GridKindNumber = "number"
	GridKindDate   = "date"
	GridKindBool   = "bool"
	GridKindList   = "list"
	GridKindOther  = "other" // only empty / not_empty
)

// GridCondition compares one class field of the object grid.
type GridCondition struct {
	Field    string `json:"field"`
	Op       string `json:"op"`
	Value    string `json:"value,omitempty"`
	Language string `json:"language,omitempty"` // localized fields only
	Kind     string `json:"-"`
}

// AssetGridFilter scopes, narrows and orders the asset grid.
type AssetGridFilter struct {
	FolderID    *int64 // direct children of this folder
	Query       string
	Type        string
	TagID       int64
	Missing     string // "", "title", "alt", "copyright" or "license"
	Duplicates  bool   // only files whose content exists more than once
	License     string // "", "expired" or "soon"
	LicenseFrom string // set by the service from License
	LicenseTo   string
	UpdatedFrom string // YYYY-MM-DD, inclusive
	UpdatedTo   string // YYYY-MM-DD, inclusive
	Sort        string
	Direction   string
	Page        int
	PerPage     int
	LinkedIDs   []int64
}

// GridFilter is a saved filter of one user. The content belongs to the
// studio; the server checks every value again when a listing runs.
type GridFilter struct {
	ID     int64           `json:"id"`
	Grid   string          `json:"grid"`
	Name   string          `json:"name"`
	Filter json.RawMessage `json:"filter"`
}
