package core

// Notifications + workflows (ReferenceCMS style, minimal): a per-user
// inbox and a places/transitions model for element states.

import "time"

// Notification is one inbox entry (user_id NULL = broadcast).
type Notification struct {
	ID        int64      `json:"id"`
	UserID    *int64     `json:"user_id"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Kind      string     `json:"kind"`
	ReadAt    *time.Time `json:"read_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// WorkflowDefinition describes one workflow: places and the allowed
// transitions between them (loaded from the project config).
type WorkflowDefinition struct {
	// Key is the workflow identifier (e.g. "publishing").
	Key string `json:"key"`
	// Label is the display name.
	Label string `json:"label"`
	// InitialPlace is the place new elements start in.
	InitialPlace string            `json:"initial_place"`
	Places       map[string]string `json:"places"`        // place key -> label
	Transitions  []Transition      `json:"transitions"`   // allowed moves
	ElementKinds []string          `json:"element_kinds"` // document|asset|object
}

// Transition is one allowed place change.
type Transition struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label"`
}

// WorkflowState is the current state of one element in one workflow.
type WorkflowState struct {
	ElementKind string    `json:"element_kind"`
	ElementID   int64     `json:"element_id"`
	Workflow    string    `json:"workflow"`
	Place       string    `json:"place"`
	PlaceLabel  string    `json:"place_label,omitempty"`
	UpdatedBy   *int64    `json:"updated_by"`
	UpdatedAt   time.Time `json:"updated_at"`
}
