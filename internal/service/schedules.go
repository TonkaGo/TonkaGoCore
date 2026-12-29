package service

// ScheduleService (editor-style planned publishing): schedules store
// publish/unpublish actions for documents and objects; a background
// dispatcher (wired in app.go) executes them when due. Assets carry no
// published state and are not schedulable.

import (
	"context"
	"fmt"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// Schedule kinds and actions (validated; the DB CHECKs back them).
const (
	ScheduleKindDocument = "document"
	ScheduleKindObject   = "object"

	// editor-style schedule actions: publish/unpublish the latest
	// working state, delete the element, or publish a pinned
	// version (version_number required).
	ScheduleActionPublish        = "publish"
	ScheduleActionUnpublish      = "unpublish"
	ScheduleActionDelete         = "delete"
	ScheduleActionPublishVersion = "publish_version"
)

// ScheduleStore is the persistence the service needs.
type ScheduleStore interface {
	ListForElement(ctx context.Context, kind string, id int64) ([]store.Schedule, error)
	Insert(ctx context.Context, kind string, id int64, action string, scheduledAt time.Time, userID *int64, versionNumber *int32) (store.Schedule, error)
	Update(ctx context.Context, kind string, id int64, scheduleID int64, action string, scheduledAt time.Time, versionNumber *int32, userID *int64) (store.Schedule, error)
	Delete(ctx context.Context, scheduleID int64, kind string, id int64) error
	DeleteForElement(ctx context.Context, kind string, id int64) error
	Due(ctx context.Context, limit int32) ([]store.Schedule, error)
	MarkExecuted(ctx context.Context, scheduleID int64, message *string) error
}

// ScheduleService plans and executes element schedules.
type ScheduleService struct {
	store     ScheduleStore
	documents *DocumentService
	objects   *ObjectService
	// access reloads the scheduling user's rights at execution
	// time; nil fails closed (due schedules are recorded as
	// failed instead of running as admin).
	access AccessStore
}

// NewScheduleService wires the service. The optional access store
// reloads the scheduling user's current rights in ExecuteDue;
// production wiring must pass it (store.NewAccess).
func NewScheduleService(store ScheduleStore, documents *DocumentService, objects *ObjectService, access ...AccessStore) *ScheduleService {
	service := &ScheduleService{store: store, documents: documents, objects: objects}
	for _, loader := range access {
		if loader != nil {
			service.access = loader
		}
	}
	return service
}

// scheduleActionRight maps an action to the element right it needs:
// publishing actions require publish, delete requires delete. The
// save right alone never suffices to plan an action that will run
// unattended later.
func scheduleActionRight(action string) core.PathRight {
	if action == ScheduleActionDelete {
		return core.RightDelete
	}
	return core.RightPublish
}

// validScheduleKind reports whether schedules exist for the kind.
func validScheduleKind(kind string) bool {
	return kind == ScheduleKindDocument || kind == ScheduleKindObject
}

// validScheduleAction reports whether the action is known.
func validScheduleAction(action string) bool {
	switch action {
	case ScheduleActionPublish, ScheduleActionUnpublish, ScheduleActionDelete, ScheduleActionPublishVersion:
		return true
	}
	return false
}

// List returns the schedules of an element (view right required).
func (s *ScheduleService) List(ctx context.Context, access core.UserAccess, kind string, id int64) ([]store.Schedule, error) {
	if !validScheduleKind(kind) {
		return nil, fmt.Errorf("%w: Schedules are only available for documents and objects", core.ErrInvalid)
	}
	if err := s.requireElementRight(ctx, access, kind, id, core.RightView); err != nil {
		return nil, err
	}
	return s.store.ListForElement(ctx, kind, id)
}

// Add plans one action (the right matching the action is required:
// publish for publish/unpublish/publish_version, delete for delete).
// versionNumber pins the version to publish at execution time; nil
// keeps the previous behaviour (latest working state).
func (s *ScheduleService) Add(ctx context.Context, access core.UserAccess, userID int64, kind string, id int64, action string, scheduledAt time.Time, versionNumber *int32) (store.Schedule, error) {
	if !validScheduleKind(kind) {
		return store.Schedule{}, fmt.Errorf("%w: Schedules are only available for documents and objects", core.ErrInvalid)
	}
	if !validScheduleAction(action) {
		return store.Schedule{}, fmt.Errorf("%w: Action must be publish or unpublish", core.ErrInvalid)
	}
	if scheduledAt.IsZero() {
		return store.Schedule{}, fmt.Errorf("%w: Date and time missing", core.ErrInvalid)
	}
	if err := validateScheduleTime(scheduledAt); err != nil {
		return store.Schedule{}, err
	}
	if err := s.requireElementRight(ctx, access, kind, id, scheduleActionRight(action)); err != nil {
		return store.Schedule{}, err
	}
	if versionNumber != nil && *versionNumber < 1 {
		return store.Schedule{}, fmt.Errorf("%w: Version number must be positive", core.ErrInvalid)
	}
	if action == ScheduleActionPublishVersion && versionNumber == nil {
		return store.Schedule{}, fmt.Errorf("%w: The publish_version action needs a version number", core.ErrInvalid)
	}
	return s.store.Insert(ctx, kind, id, action, scheduledAt, &userID, versionNumber)
}

// validateScheduleTime rejects past scheduled times (a one-minute
// grace absorbs clock skew and minute-precision time pickers):
// a past-due action would otherwise fire at the next dispatcher
// pass instead of at a/planned moment the planner chose.
func validateScheduleTime(scheduledAt time.Time) error {
	if scheduledAt.Before(time.Now().Add(-time.Minute)) {
		return fmt.Errorf("%w: Date and time must be in the future", core.ErrInvalid)
	}
	return nil
}

// Update changes one pending schedule (the right matching the new
// action is required); executed rows are immutable.
func (s *ScheduleService) Update(ctx context.Context, access core.UserAccess, kind string, id int64, scheduleID int64, action string, scheduledAt time.Time, versionNumber *int32) (store.Schedule, error) {
	if !validScheduleKind(kind) {
		return store.Schedule{}, fmt.Errorf("%w: Schedules are only available for documents and objects", core.ErrInvalid)
	}
	if !validScheduleAction(action) {
		return store.Schedule{}, fmt.Errorf("%w: Action must be publish or unpublish", core.ErrInvalid)
	}
	if scheduledAt.IsZero() {
		return store.Schedule{}, fmt.Errorf("%w: Date and time missing", core.ErrInvalid)
	}
	if err := validateScheduleTime(scheduledAt); err != nil {
		return store.Schedule{}, err
	}
	if versionNumber != nil && *versionNumber < 1 {
		return store.Schedule{}, fmt.Errorf("%w: Version number must be positive", core.ErrInvalid)
	}
	if action == ScheduleActionPublishVersion && versionNumber == nil {
		return store.Schedule{}, fmt.Errorf("%w: The publish_version action needs a version number", core.ErrInvalid)
	}
	if err := s.requireElementRight(ctx, access, kind, id, scheduleActionRight(action)); err != nil {
		return store.Schedule{}, err
	}
	// Rebind the schedule to the editor who chose the new action,
	// time and version: it later runs under this user's CURRENT
	// rights and is attributed to them, so an edit cannot leave a
	// changed action running under the original planner's identity.
	editor := access.UserID
	return s.store.Update(ctx, kind, id, scheduleID, action, scheduledAt, versionNumber, &editor)
}

// Delete removes one pending schedule. Cancelling it needs the right
// that planning the stored action needed (publish/unpublish/delete, as
// Add and Update require), so a save-only editor cannot cancel a
// publisher's scheduled takedown or release.
func (s *ScheduleService) Delete(ctx context.Context, access core.UserAccess, kind string, id int64, scheduleID int64) error {
	if !validScheduleKind(kind) {
		return fmt.Errorf("%w: Schedules are only available for documents and objects", core.ErrInvalid)
	}
	schedules, err := s.store.ListForElement(ctx, kind, id)
	if err != nil {
		return err
	}
	var target *store.Schedule
	for i := range schedules {
		if schedules[i].ID == scheduleID {
			target = &schedules[i]
			break
		}
	}
	if target == nil {
		return core.ErrNotFound
	}
	if err := s.requireElementRight(ctx, access, kind, id, scheduleActionRight(target.Action)); err != nil {
		return err
	}
	return s.store.Delete(ctx, scheduleID, kind, id)
}

// CleanupElement removes the schedules of a deleted element (wired as
// extrasCleaner).
func (s *ScheduleService) CleanupElement(ctx context.Context, kind string, id int64) error {
	if !validScheduleKind(kind) {
		return nil
	}
	return s.store.DeleteForElement(ctx, kind, id)
}

// ExecuteDue runs every due schedule under the scheduling user's
// CURRENT rights (reloaded per schedule): a role change or account
// deletion since planning must not let the action run with powers
// the planner no longer — or never — had. Schedules without a
// resolvable scheduling user fail closed and are recorded with the
// reason instead of running as admin. One failure does not block
// the others. Returns the number of processed schedules.
func (s *ScheduleService) ExecuteDue(ctx context.Context, limit int32) (int, error) {
	due, err := s.store.Due(ctx, limit)
	if err != nil {
		return 0, err
	}
	executed := 0
	for _, schedule := range due {
		err := s.executeScheduled(ctx, schedule)
		executed++
		var message *string
		if err != nil {
			text := err.Error()
			message = &text
		}
		if markErr := s.store.MarkExecuted(ctx, schedule.ID, message); markErr != nil {
			return executed, markErr
		}
	}
	return executed, nil
}

// executeScheduled reloads the scheduling user's access and runs
// the schedule under it; the underlying document/object services
// re-check the action's right against this access, so a planner who
// lost publish/delete rights in the meantime cannot act.
func (s *ScheduleService) executeScheduled(ctx context.Context, schedule store.Schedule) error {
	if schedule.UserID == nil || *schedule.UserID <= 0 {
		return fmt.Errorf("without a scheduling user the schedule is not executed")
	}
	if s.access == nil {
		return fmt.Errorf("no permission loader configured; schedule is not executed")
	}
	access, err := s.access.Load(ctx, *schedule.UserID)
	if err != nil {
		return fmt.Errorf("scheduling user %d: %w", *schedule.UserID, err)
	}
	access.UserID = *schedule.UserID
	return s.execute(ctx, access, schedule)
}

// execute applies one schedule; the audit user is the one who planned
// the action (0 when the user was deleted in the meantime).
func (s *ScheduleService) execute(ctx context.Context, access core.UserAccess, schedule store.Schedule) error {
	userID := int64(0)
	if schedule.UserID != nil {
		userID = *schedule.UserID
	}
	switch schedule.ElementKind {
	case ScheduleKindDocument:
		return s.executeDocument(ctx, access, userID, schedule)
	case ScheduleKindObject:
		return s.executeObject(ctx, access, userID, schedule)
	default:
		return fmt.Errorf("unknown element type %s", schedule.ElementKind)
	}
}

// executeDocument publishes (pinned version when set, otherwise
// draft editables preferred with live fallback) or unpublishes.
func (s *ScheduleService) executeDocument(ctx context.Context, access core.UserAccess, userID int64, schedule store.Schedule) error {
	switch schedule.Action {
	case ScheduleActionDelete:
		return s.documents.Delete(ctx, access, schedule.ElementID)
	case ScheduleActionPublishVersion:
		if schedule.VersionNumber == nil {
			return fmt.Errorf("publish_version without a version number")
		}
		_, err := s.documents.PublishVersion(ctx, access, userID, schedule.ElementID, int(*schedule.VersionNumber))
		return err
	case ScheduleActionPublish:
		if schedule.VersionNumber != nil {
			_, err := s.documents.PublishVersion(ctx, access, userID, schedule.ElementID, int(*schedule.VersionNumber))
			return err
		}
		editables, err := s.documents.ListEditablesDraft(ctx, access, schedule.ElementID)
		if err != nil {
			return err
		}
		if len(editables) == 0 {
			editables, err = s.documents.ListEditablesPublished(ctx, schedule.ElementID)
			if err != nil {
				return err
			}
		}
		_, err = s.documents.Publish(ctx, access, userID, schedule.ElementID, editables)
		return err
	case ScheduleActionUnpublish:
		_, err := s.documents.Unpublish(ctx, access, userID, schedule.ElementID)
		return err
	default:
		return fmt.Errorf("unknown action %s", schedule.Action)
	}
}

// executeObject publishes (pinned version when set, otherwise the
// latest working version as optimistic-lock base) or unpublishes.
func (s *ScheduleService) executeObject(ctx context.Context, access core.UserAccess, userID int64, schedule store.Schedule) error {
	object, err := s.objects.Get(ctx, access, schedule.ElementID)
	if err != nil {
		return err
	}
	if object == nil {
		return core.ErrNotFound
	}
	history, err := s.objects.History(ctx, access, schedule.ElementID)
	if err != nil {
		return err
	}
	baseVersion := 0
	if len(history) > 0 {
		baseVersion = history[0].Number
	}
	if schedule.VersionNumber != nil {
		baseVersion = int(*schedule.VersionNumber)
	}
	switch schedule.Action {
	case ScheduleActionDelete:
		return s.objects.Delete(ctx, access, schedule.ElementID)
	case ScheduleActionPublishVersion:
		if schedule.VersionNumber == nil {
			return fmt.Errorf("publish_version without a version number")
		}
		if object.Published {
			return nil // already in the target state
		}
		_, err = s.objects.Publish(ctx, access, userID, schedule.ElementID, baseVersion)
		return err
	case ScheduleActionPublish:
		if object.Published {
			return nil // already in the target state
		}
		_, err = s.objects.Publish(ctx, access, userID, schedule.ElementID, baseVersion)
		return err
	case ScheduleActionUnpublish:
		if !object.Published {
			return nil
		}
		_, err = s.objects.Unpublish(ctx, access, userID, schedule.ElementID, baseVersion)
		return err
	default:
		return fmt.Errorf("unknown action %s", schedule.Action)
	}
}

// requireElementRight loads the element and checks the right on its
// path (schedule administration follows element rights).
func (s *ScheduleService) requireElementRight(ctx context.Context, access core.UserAccess, kind string, id int64, right core.PathRight) error {
	if !validScheduleKind(kind) {
		return fmt.Errorf("%w: unknown element type %s", core.ErrInvalid, kind)
	}
	if kind == ScheduleKindDocument {
		document, err := s.documents.Get(ctx, access, id)
		if err != nil {
			return err
		}
		if document == nil {
			return core.ErrNotFound
		}
		return requireRight(access, core.ElementDocument, document.Path, right)
	}
	object, err := s.objects.Get(ctx, access, id)
	if err != nil {
		return err
	}
	if object == nil {
		return core.ErrNotFound
	}
	return requireRight(access, core.ElementObject, object.Path, right)
}
