package core

// Classification store types (ReferenceCMS-style): reusable typed
// attribute definitions grouped for assignment to object classes.

// ClassificationKeyTypes are the value types a classification key
// can declare; they map onto object field types at assignment.
const (
	ClassificationText    = "text"
	ClassificationSelect  = "select"
	ClassificationNumber  = "number"
	ClassificationBoolean = "boolean"
)

// ClassificationKey is one typed attribute definition of a group.
type ClassificationKey struct {
	ID          int64    `json:"id"`
	GroupID     int64    `json:"group_id"`
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Options     []string `json:"options"`
	Unit        string   `json:"unit"`
	Description string   `json:"description"`
}

// ClassificationGroup bundles related classification keys.
type ClassificationGroup struct {
	ID          int64               `json:"id"`
	Key         string              `json:"key"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Keys        []ClassificationKey `json:"keys"`
}
