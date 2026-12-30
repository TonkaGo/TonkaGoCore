package store

// Notifications persistence (per-user inbox, broadcasts via NULL
// user_id).

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
	"github.com/jackc/pgx/v5"
)

// Notifications provides the inbox persistence.
type Notifications struct {
	queries *sqlc.Queries
}

func NewNotifications(queries *sqlc.Queries) *Notifications {
	return &Notifications{queries: queries}
}

// int64OrNull maps 0 to NULL (broadcast rows).
func int64OrNull(value int64) *int64 {
	if value <= 0 {
		return nil
	}
	return &value
}

// List returns the newest entries for a user (broadcasts included).
func (r *Notifications) List(ctx context.Context, userID int64) ([]core.Notification, error) {
	rows, err := r.queries.ListNotifications(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	result := make([]core.Notification, 0, len(rows))
	for _, row := range rows {
		var readAt *time.Time
		if row.UserReadAt.Valid {
			readAt = &row.UserReadAt.Time
		} else if row.ReadAt.Valid {
			readAt = &row.ReadAt.Time
		}
		result = append(result, core.Notification{
			ID: row.ID, UserID: row.UserID, Title: row.Title, Body: row.Body,
			Kind: row.Kind, ReadAt: readAt, CreatedAt: row.CreatedAt.Time,
		})
	}
	return result, nil
}

// Insert stores one notification (user_id 0 = broadcast).
func (r *Notifications) Insert(ctx context.Context, userID int64, title, body, kind string) (core.Notification, error) {
	row, err := r.queries.InsertNotification(ctx, sqlc.InsertNotificationParams{
		UserID: int64OrNull(userID), Title: title, Body: body, Kind: kind,
	})
	if err != nil {
		return core.Notification{}, mapError(err)
	}
	return core.Notification{ID: row.ID, UserID: row.UserID, Title: row.Title, Body: row.Body, Kind: row.Kind, CreatedAt: row.CreatedAt.Time}, nil
}

// MarkRead marks one entry read for this user (per-user state, so
// broadcasts work too); ErrNotFound when missing or foreign.
func (r *Notifications) MarkRead(ctx context.Context, userID int64, id int64) error {
	affected, err := r.queries.MarkNotificationRead(ctx, sqlc.MarkNotificationReadParams{ID: id, UserID: userID})
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// UnreadCount counts unread entries (broadcasts included).
func (r *Notifications) UnreadCount(ctx context.Context, userID int64) (int64, error) {
	count, err := r.queries.CountUnreadNotifications(ctx, userID)
	return count, mapError(err)
}

// Delete removes one of the user's own entries; broadcasts are
// dismissed per user instead (the shared row stays for everyone
// else). ErrNotFound when missing or foreign.
func (r *Notifications) Delete(ctx context.Context, userID int64, id int64) error {
	affected, err := r.queries.DeleteNotification(ctx, sqlc.DeleteNotificationParams{ID: id, UserID: int64OrNull(userID)})
	if err != nil {
		return mapError(err)
	}
	if affected > 0 {
		return nil
	}
	dismissed, err := r.queries.DismissNotification(ctx, sqlc.DismissNotificationParams{ID: id, UserID: userID})
	if err != nil {
		return mapError(err)
	}
	if dismissed == 0 {
		return core.ErrNotFound
	}
	return nil
}

// WorkflowStates persists element workflow states.
type WorkflowStates struct {
	queries *sqlc.Queries
}

func NewWorkflowStates(queries *sqlc.Queries) *WorkflowStates {
	return &WorkflowStates{queries: queries}
}

// Get returns the state of one element (nil when none).
func (r *WorkflowStates) Get(ctx context.Context, kind string, id int64, workflow string) (*core.WorkflowState, error) {
	row, err := r.queries.GetWorkflowState(ctx, sqlc.GetWorkflowStateParams{
		ElementKind: kind, ElementID: id, Workflow: workflow,
	})
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	return &core.WorkflowState{
		ElementKind: row.ElementKind, ElementID: row.ElementID,
		Workflow: row.Workflow, Place: row.Place, UpdatedBy: row.UpdatedBy, UpdatedAt: row.UpdatedAt.Time,
	}, nil
}

// Set stores/updates the state.
func (r *WorkflowStates) Set(ctx context.Context, kind string, id int64, workflow, place, fromPlace string, userID *int64) (core.WorkflowState, error) {
	row, err := r.queries.CompareAndSetWorkflowState(ctx, sqlc.CompareAndSetWorkflowStateParams{
		ElementKind: kind, ElementID: id, Workflow: workflow, Place: place, UpdatedBy: userID, Place_2: fromPlace,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// The stored place moved since the caller read it: the
			// transition is no longer valid from the current place.
			return core.WorkflowState{}, fmt.Errorf("%w: the workflow state changed in the meantime, please try again", core.ErrConflict)
		}
		return core.WorkflowState{}, mapError(err)
	}
	return core.WorkflowState{
		ElementKind: row.ElementKind, ElementID: row.ElementID,
		Workflow: row.Workflow, Place: row.Place, UpdatedBy: row.UpdatedBy, UpdatedAt: row.UpdatedAt.Time,
	}, nil
}

// CleanupElement removes all states of a deleted element.
func (r *WorkflowStates) CleanupElement(ctx context.Context, kind string, id int64) error {
	_, err := r.queries.DeleteWorkflowStates(ctx, sqlc.DeleteWorkflowStatesParams{ElementKind: kind, ElementID: id})
	return mapError(err)
}
