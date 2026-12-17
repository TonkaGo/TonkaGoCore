package core

// Element extras shared by documents, assets and objects
// (editor-style): predefined properties, per-element properties (with
// tree inheritance), tags and notes. One implementation serves all
// element kinds — no duplicated feature code.

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Element kinds used by the extras API.
const (
	ElementKindDocument = "document"
	ElementKindAsset    = "asset"
	ElementKindObject   = "object"
)

// Property value types (editor-style).
const (
	PropertyTypeText     = "text"
	PropertyTypeInt      = "int"
	PropertyTypeBool     = "bool"
	PropertyTypeSelect   = "select"
	PropertyTypeDocument = "document"
	PropertyTypeAsset    = "asset"
	PropertyTypeObject   = "object"
)

// PropertyTypes is the closed set of valid property types.
var PropertyTypes = []string{
	PropertyTypeText, PropertyTypeInt, PropertyTypeBool, PropertyTypeSelect,
	PropertyTypeDocument, PropertyTypeAsset, PropertyTypeObject,
}

// PredefinedProperty is a property definition an operator configures in
// the studio (Verwaltung): key, type, default value, inheritance and
// which element kinds offer it.
type PredefinedProperty struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Key          string    `json:"key"`
	Type         string    `json:"type"`
	Data         string    `json:"data"`
	Description  string    `json:"description"`
	Inheritable  bool      `json:"inheritable"`
	ElementTypes []string  `json:"element_types"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// NewPredefinedProperty is the create/update payload.
type NewPredefinedProperty struct {
	Name         string   `json:"name"`
	Key          string   `json:"key"`
	Type         string   `json:"type"`
	Data         string   `json:"data"`
	Description  string   `json:"description"`
	Inheritable  bool     `json:"inheritable"`
	ElementTypes []string `json:"element_types"`
}

// ElementProperty is one property of an element. Inherited entries
// carry the source path (the ancestor they came from) and cannot be
// edited at the element itself.
type ElementProperty struct {
	Key         string `json:"key"`
	Type        string `json:"type"`
	Data        string `json:"data"`
	Inheritable bool   `json:"inheritable"`
	Inherited   bool   `json:"inherited"`
	SourcePath  string `json:"source_path,omitempty"`
}

// ElementAncestor is one ancestor element in the tree (id + path,
// nearest first) used for property inheritance.
type ElementAncestor struct {
	ID   int64
	Path string
}

// Tag is one tag in the tag tree.
type Tag struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	ParentID  *int64    `json:"parent_id"`
	CreatedAt time.Time `json:"created_at"`
}

// NewTag is the create/update payload of a tag.
type NewTag struct {
	Name     string `json:"name"`
	ParentID *int64 `json:"parent_id"`
}

// ElementNote is a note or event attached to an element.
type ElementNote struct {
	ID          int64     `json:"id"`
	ElementKind string    `json:"element_kind"`
	ElementID   int64     `json:"element_id"`
	Type        string    `json:"type"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Username    string    `json:"username,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// ElementNoteEntry is a note of the cross-element overview: the note
// plus the path of its element (shown and used to open it).
type ElementNoteEntry struct {
	ElementNote
	Path string `json:"path"`
}

// NewElementNote is the create payload.
type NewElementNote struct {
	Type        string `json:"type"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// ElementExtrasSnapshot bundles the extras of one element for the
// studio (one request instead of three).
type ElementExtrasSnapshot struct {
	Properties []ElementProperty `json:"properties"`
	Tags       []Tag             `json:"tags"`
	Notes      []ElementNote     `json:"notes"`
}

// ValidElementKind reports whether the API element kind is known.
func ValidElementKind(kind string) bool {
	return kind == ElementKindDocument || kind == ElementKindAsset || kind == ElementKindObject
}

// ValidPropertyType reports whether the property type is known.
func ValidPropertyType(t string) bool {
	for _, candidate := range PropertyTypes {
		if candidate == t {
			return true
		}
	}
	return false
}

// ElementDescendant is one descendant element with its path (for
// per-descendant rights checks during tag propagation).
type ElementDescendant struct {
	ID   int64
	Path string
}

// ValidatePropertyData checks the stored data against the type: bool
// must be true/false, int must be numeric, relation types must carry
// an id (links stay ID-based so path changes keep them working),
// select must be a single value.
func ValidatePropertyData(propertyType, data string) error {
	switch propertyType {
	case PropertyTypeBool:
		lower := strings.ToLower(data)
		if lower != "true" && lower != "false" && data != "" {
			return fmt.Errorf("%w: bool-Property erwartet true/false", ErrInvalid)
		}
		return nil
	case PropertyTypeInt:
		if data == "" {
			return nil
		}
		if _, err := strconv.ParseInt(strings.TrimSpace(data), 10, 64); err != nil {
			return fmt.Errorf("%w: int-Property erwartet eine Zahl", ErrInvalid)
		}
		return nil
	case PropertyTypeSelect:
		if strings.ContainsAny(data, "\n,") {
			return fmt.Errorf("%w: select-Property erwartet einen einzelnen Wert", ErrInvalid)
		}
		return nil
	case PropertyTypeDocument, PropertyTypeAsset, PropertyTypeObject:
		if data == "" {
			return nil
		}
		id, err := strconv.ParseInt(strings.TrimSpace(data), 10, 64)
		if err != nil || id < 1 {
			return fmt.Errorf("%w: Relation-Property erwartet eine Element-ID", ErrInvalid)
		}
		return nil
	default: // text
		return nil
	}
}
