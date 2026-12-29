package service

// Workflows + notifications (editor style, minimal): workflows are
// defined in the project (JSON file in the config dir), elements carry
// a place per workflow; transitions validate place + rights. The
// notifications inbox receives system events (per user or broadcast).

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// WorkflowStore is the persistence the service needs.
type WorkflowStore interface {
	Get(ctx context.Context, kind string, id int64, workflow string) (*core.WorkflowState, error)
	Set(ctx context.Context, kind string, id int64, workflow, place, fromPlace string, userID *int64) (core.WorkflowState, error)
	CleanupElement(ctx context.Context, kind string, id int64) error
}

// NotificationsStore is the inbox persistence the service needs.
type NotificationsStore interface {
	List(ctx context.Context, userID int64) ([]core.Notification, error)
	Insert(ctx context.Context, userID int64, title, body, kind string) (core.Notification, error)
	MarkRead(ctx context.Context, userID, id int64) error
	UnreadCount(ctx context.Context, userID int64) (int64, error)
	Delete(ctx context.Context, userID, id int64) error
}

// WorkflowService loads workflow definitions and moves elements.
type WorkflowService struct {
	store       WorkflowStore
	definitions map[string]core.WorkflowDefinition
}

// NewWorkflowService wires the service.
func NewWorkflowService(store WorkflowStore, definitions []core.WorkflowDefinition) *WorkflowService {
	indexed := map[string]core.WorkflowDefinition{}
	for _, definition := range definitions {
		indexed[definition.Key] = definition
	}
	return &WorkflowService{store: store, definitions: indexed}
}

// LoadWorkflowDefinitions parses a project JSON file (config/
// workflows.json — stdlib, no extra dependency): workflows: <key>:
// {label, initial_place, places, transitions, element_kinds}.
func LoadWorkflowDefinitions(path string) ([]core.WorkflowDefinition, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read workflows: %w", err)
	}
	var document struct {
		Workflows map[string]struct {
			Label        string            `json:"label"`
			InitialPlace string            `json:"initial_place"`
			Places       map[string]string `json:"places"`
			Transitions  []struct {
				From  string `json:"from"`
				To    string `json:"to"`
				Label string `json:"label"`
				Right string `json:"right"`
			} `json:"transitions"`
			ElementKinds []string `json:"element_kinds"`
		} `json:"workflows"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("parse workflows: %w", err)
	}
	definitions := []core.WorkflowDefinition{}
	for key, workflow := range document.Workflows {
		definition := core.WorkflowDefinition{
			Key: key, Label: workflow.Label, InitialPlace: workflow.InitialPlace,
			Places: workflow.Places, ElementKinds: workflow.ElementKinds,
		}
		for _, transition := range workflow.Transitions {
			parsed := core.Transition{
				From: transition.From, To: transition.To, Label: transition.Label, Right: transition.Right,
			}
			if _, ok := parsed.RequiredRight(); !ok {
				return nil, fmt.Errorf("parse workflows: workflow %q, %s → %s: unknown right %q (save, publish, rename, delete)", key, parsed.From, parsed.To, parsed.Right)
			}
			definition.Transitions = append(definition.Transitions, parsed)
		}
		definitions = append(definitions, definition)
	}
	sort.Slice(definitions, func(i, j int) bool { return definitions[i].Key < definitions[j].Key })
	return definitions, nil
}

// List returns the configured workflows.
func (s *WorkflowService) List() []core.WorkflowDefinition {
	result := make([]core.WorkflowDefinition, 0, len(s.definitions))
	keys := make([]string, 0, len(s.definitions))
	for key := range s.definitions {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		result = append(result, s.definitions[key])
	}
	return result
}

// State returns the current state of one element in one workflow (the
// initial place when no state exists).
func (s *WorkflowService) State(ctx context.Context, access core.UserAccess, kind, workflowKey string, id int64) (*core.WorkflowState, error) {
	definition, ok := s.definitions[workflowKey]
	if !ok {
		return nil, fmt.Errorf("%w: unknown workflow %q", core.ErrNotFound, workflowKey)
	}
	state, err := s.store.Get(ctx, kind, id, workflowKey)
	if err != nil {
		return nil, err
	}
	if state == nil {
		return &core.WorkflowState{
			ElementKind: kind, ElementID: id, Workflow: workflowKey,
			Place: definition.InitialPlace, PlaceLabel: definition.Places[definition.InitialPlace],
		}, nil
	}
	state.PlaceLabel = definition.Places[state.Place]
	return state, nil
}

// Transition moves an element along an allowed transition and returns
// the new state; wrong place/kind or unknown transitions are conflicts.
// path is the element's path, for the right the transition asks for.
func (s *WorkflowService) Transition(ctx context.Context, access core.UserAccess, userID int64, kind, workflowKey string, id int64, path, toPlace string) (*core.WorkflowState, error) {
	definition, ok := s.definitions[workflowKey]
	if !ok {
		return nil, fmt.Errorf("%w: unknown workflow %q", core.ErrNotFound, workflowKey)
	}
	allowed := false
	for _, elementKind := range definition.ElementKinds {
		if elementKind == kind {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, fmt.Errorf("%w: Workflow does not apply to %s", core.ErrConflict, kind)
	}
	current, err := s.State(ctx, access, kind, workflowKey, id)
	if err != nil {
		return nil, err
	}
	for _, transition := range definition.Transitions {
		if transition.From == current.Place && transition.To == toPlace {
			right, ok := transition.RequiredRight()
			if !ok || (!access.IsAdmin && !access.Allows(core.ElementType(kind), path, right)) {
				return nil, core.ErrForbidden
			}
			// Compare-and-swap on the place read above: a concurrent
			// transition that already moved the element yields a conflict
			// instead of applying a transition not defined from the new place.
			newState, err := s.store.Set(ctx, kind, id, workflowKey, toPlace, current.Place, &userID)
			if err != nil {
				return nil, err
			}
			newState.PlaceLabel = definition.Places[newState.Place]
			return &newState, nil
		}
	}
	return nil, fmt.Errorf("%w: transition %s → %s is not allowed", core.ErrConflict, current.Place, toPlace)
}

// CleanupElement removes states of a deleted element (wired into the
// delete use cases).
func (s *WorkflowService) CleanupElement(ctx context.Context, kind string, id int64) error {
	return s.store.CleanupElement(ctx, kind, id)
}

// NotificationsService manages the per-user inbox.
type NotificationsService struct {
	store NotificationsStore
}

// NewNotificationsService wires the service.
func NewNotificationsService(store NotificationsStore) *NotificationsService {
	return &NotificationsService{store: store}
}

// List returns the inbox of the session user (broadcasts included).
func (s *NotificationsService) List(ctx context.Context, access core.UserAccess) ([]core.Notification, error) {
	if access.UserID <= 0 && !access.IsAdmin {
		return nil, core.ErrForbidden
	}
	return s.store.List(ctx, access.UserID)
}

// UnreadCount counts unread entries.
func (s *NotificationsService) UnreadCount(ctx context.Context, access core.UserAccess) (int64, error) {
	if access.UserID <= 0 && !access.IsAdmin {
		return 0, core.ErrForbidden
	}
	return s.store.UnreadCount(ctx, access.UserID)
}

// Notify inserts a notification for a user (0 = broadcast) and is the
// shared entry point for system events/jobs.
func (s *NotificationsService) Notify(ctx context.Context, userID int64, title, body, kind string) (core.Notification, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return core.Notification{}, fmt.Errorf("%w: Title missing", core.ErrInvalid)
	}
	return s.store.Insert(ctx, userID, title, body, kind)
}

// MarkRead marks one of the user's entries read; foreign entries are
// not found.
func (s *NotificationsService) MarkRead(ctx context.Context, access core.UserAccess, id int64) error {
	return s.store.MarkRead(ctx, access.UserID, id)
}

// Delete removes one of the user's entries; foreign entries are not
// found.
func (s *NotificationsService) Delete(ctx context.Context, access core.UserAccess, id int64) error {
	return s.store.Delete(ctx, access.UserID, id)
}
