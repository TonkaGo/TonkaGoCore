package store

// Element schedules persistence (planned publishing).

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// Schedule is one planned element action. VersionNumber optionally
// pins the version to publish at execution time (nil = latest
// working state, the previous behaviour).
type Schedule struct {
	ID            int64      `json:"id"`
	ElementKind   string     `json:"element_kind"`
	ElementID     int64      `json:"element_id"`
	Action        string     `json:"action"`
	ScheduledAt   time.Time  `json:"scheduled_at"`
	UserID        *int64     `json:"user_id"`
	VersionNumber *int32     `json:"version_number,omitempty"`
	ExecutedAt    *time.Time `json:"executed_at"`
	Error         *string    `json:"error"`
	CreatedAt     time.Time  `json:"created_at"`
}

// Schedules provides the schedule persistence.
type Schedules struct {
	queries *sqlc.Queries
}

func NewSchedules(queries *sqlc.Queries) *Schedules {
	return &Schedules{queries: queries}
}

// ListForElement returns the pending and executed schedules of an
// element, oldest first.
func (r *Schedules) ListForElement(ctx context.Context, kind string, id int64) ([]Schedule, error) {
	rows, err := r.queries.ListElementSchedules(ctx, sqlc.ListElementSchedulesParams{
		ElementKind: kind, ElementID: id,
	})
	if err != nil {
		return nil, mapError(err)
	}
	schedules := make([]Schedule, 0, len(rows))
	for _, row := range rows {
		schedules = append(schedules, mapSchedule(row))
	}
	return schedules, nil
}

// Insert plans one action (versionNumber nil = latest at due time).
func (r *Schedules) Insert(ctx context.Context, kind string, id int64, action string, scheduledAt time.Time, userID *int64, versionNumber *int32) (Schedule, error) {
	row, err := r.queries.InsertElementSchedule(ctx, sqlc.InsertElementScheduleParams{
		ElementKind:   kind,
		ElementID:     id,
		Action:        action,
		ScheduledAt:   pgtype.Timestamptz{Time: scheduledAt, Valid: true},
		UserID:        userID,
		VersionNumber: versionNumber,
	})
	if err != nil {
		return Schedule{}, mapError(err)
	}
	return mapSchedule(row), nil
}

// Update changes one pending schedule (action, time, pinned
// version). Executed rows are immutable: ErrNotFound when missing
// or already executed.
func (r *Schedules) Update(ctx context.Context, kind string, id int64, scheduleID int64, action string, scheduledAt time.Time, versionNumber *int32, userID *int64) (Schedule, error) {
	row, err := r.queries.UpdateElementSchedule(ctx, sqlc.UpdateElementScheduleParams{
		ID:            scheduleID,
		ElementKind:   kind,
		ElementID:     id,
		Column4:       action,
		Column5:       pgtype.Timestamptz{Time: scheduledAt, Valid: true},
		VersionNumber: versionNumber,
		UserID:        userID,
	})
	if err != nil {
		return Schedule{}, mapError(err)
	}
	return mapSchedule(row), nil
}

// Delete removes one schedule; ErrNotFound when missing.
func (r *Schedules) Delete(ctx context.Context, scheduleID int64, kind string, id int64) error {
	affected, err := r.queries.DeleteElementSchedule(ctx, sqlc.DeleteElementScheduleParams{
		ID: scheduleID, ElementKind: kind, ElementID: id,
	})
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// DeleteForElement removes all schedules of an element (cleanup on
// element deletion).
func (r *Schedules) DeleteForElement(ctx context.Context, kind string, id int64) error {
	_, err := r.queries.DeleteSchedulesForElement(ctx, sqlc.DeleteSchedulesForElementParams{
		ElementKind: kind, ElementID: id,
	})
	return mapError(err)
}

// Due returns up to limit pending schedules that are due.
func (r *Schedules) Due(ctx context.Context, limit int32) ([]Schedule, error) {
	rows, err := r.queries.ListDueSchedules(ctx, limit)
	if err != nil {
		return nil, mapError(err)
	}
	schedules := make([]Schedule, 0, len(rows))
	for _, row := range rows {
		schedules = append(schedules, mapSchedule(row))
	}
	return schedules, nil
}

// MarkExecuted finishes a schedule (with an optional error message).
func (r *Schedules) MarkExecuted(ctx context.Context, scheduleID int64, message *string) error {
	return mapError(r.queries.MarkScheduleExecuted(ctx, sqlc.MarkScheduleExecutedParams{
		ID: scheduleID, Error: message,
	}))
}

func mapSchedule(row sqlc.ElementSchedule) Schedule {
	return Schedule{
		ID:            row.ID,
		ElementKind:   row.ElementKind,
		ElementID:     row.ElementID,
		Action:        row.Action,
		ScheduledAt:   row.ScheduledAt.Time,
		UserID:        row.UserID,
		VersionNumber: row.VersionNumber,
		ExecutedAt:    pgTimePtr(row.ExecutedAt),
		Error:         row.Error,
		CreatedAt:     row.CreatedAt.Time,
	}
}

// pgTimePtr maps a nullable timestamp.
func pgTimePtr(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	mapped := value.Time
	return &mapped
}
