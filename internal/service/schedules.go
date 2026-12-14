package service

// ScheduleService (editor-style planned publishing): schedules store
// publish/unpublish actions for documents and objects; a background
// dispatcher (wired in app.go) executes them when due. Assets carry no
// published state and are not schedulable.

import (
	"context"
	"fmt"
	"time"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store"
)

// Schedule kinds and actions (validated; the DB CHECKs back them).
const (
	ScheduleKindDocument = "document"
	ScheduleKindObject   = "object"

	// ReferenceCMS-style schedule actions: publish/unpublish the latest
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
	Update(ctx context.Context, kind string, id int64, scheduleID int64, action string, scheduledAt time.Time, versionNumber *int32) (store.Schedule, error)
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
}

// NewScheduleService wires the service.
func NewScheduleService(store ScheduleStore, documents *DocumentService, objects *ObjectService) *ScheduleService {
	return &ScheduleService{store: store, documents: documents, objects: objects}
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
		return nil, fmt.Errorf("%w: Schedules gibt es nur für Dokumente und Objekte", core.ErrInvalid)
	}
	if err := s.requireElementRight(ctx, access, kind, id, core.RightView); err != nil {
		return nil, err
	}
	return s.store.ListForElement(ctx, kind, id)
}

// Add plans one action (save right required). versionNumber pins
// the version to publish at execution time; nil keeps the previous
// behaviour (latest working state).
func (s *ScheduleService) Add(ctx context.Context, access core.UserAccess, userID int64, kind string, id int64, action string, scheduledAt time.Time, versionNumber *int32) (store.Schedule, error) {
	if !validScheduleKind(kind) {
		return store.Schedule{}, fmt.Errorf("%w: Schedules gibt es nur für Dokumente und Objekte", core.ErrInvalid)
	}
	if !validScheduleAction(action) {
		return store.Schedule{}, fmt.Errorf("%w: Aktion muss publish oder unpublish sein", core.ErrInvalid)
	}
	if scheduledAt.IsZero() {
		return store.Schedule{}, fmt.Errorf("%w: Zeitpunkt fehlt", core.ErrInvalid)
	}
	if err := s.requireElementRight(ctx, access, kind, id, core.RightSave); err != nil {
		return store.Schedule{}, err
	}
	if versionNumber != nil && *versionNumber < 1 {
		return store.Schedule{}, fmt.Errorf("%w: Versionsnummer muss positiv sein", core.ErrInvalid)
	}
	if action == ScheduleActionPublishVersion && versionNumber == nil {
		return store.Schedule{}, fmt.Errorf("%w: Aktion publish_version braucht eine Versionsnummer", core.ErrInvalid)
	}
	return s.store.Insert(ctx, kind, id, action, scheduledAt, &userID, versionNumber)
}

// Update changes one pending schedule (save right required);
// executed rows are immutable.
func (s *ScheduleService) Update(ctx context.Context, access core.UserAccess, kind string, id int64, scheduleID int64, action string, scheduledAt time.Time, versionNumber *int32) (store.Schedule, error) {
	if !validScheduleKind(kind) {
		return store.Schedule{}, fmt.Errorf("%w: Schedules gibt es nur für Dokumente und Objekte", core.ErrInvalid)
	}
	if !validScheduleAction(action) {
		return store.Schedule{}, fmt.Errorf("%w: Aktion muss publish oder unpublish sein", core.ErrInvalid)
	}
	if scheduledAt.IsZero() {
		return store.Schedule{}, fmt.Errorf("%w: Zeitpunkt fehlt", core.ErrInvalid)
	}
	if versionNumber != nil && *versionNumber < 1 {
		return store.Schedule{}, fmt.Errorf("%w: Versionsnummer muss positiv sein", core.ErrInvalid)
	}
	if action == ScheduleActionPublishVersion && versionNumber == nil {
		return store.Schedule{}, fmt.Errorf("%w: Aktion publish_version braucht eine Versionsnummer", core.ErrInvalid)
	}
	if err := s.requireElementRight(ctx, access, kind, id, core.RightSave); err != nil {
		return store.Schedule{}, err
	}
	return s.store.Update(ctx, kind, id, scheduleID, action, scheduledAt, versionNumber)
}

// Delete removes one pending schedule (save right required).
func (s *ScheduleService) Delete(ctx context.Context, access core.UserAccess, kind string, id int64, scheduleID int64) error {
	if !validScheduleKind(kind) {
		return fmt.Errorf("%w: Schedules gibt es nur für Dokumente und Objekte", core.ErrInvalid)
	}
	if err := s.requireElementRight(ctx, access, kind, id, core.RightSave); err != nil {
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

// ExecuteDue runs every due schedule (system context, admin access);
// errors are recorded per schedule, one failure does not block the
// others. Returns the number of executed schedules.
func (s *ScheduleService) ExecuteDue(ctx context.Context, limit int32) (int, error) {
	due, err := s.store.Due(ctx, limit)
	if err != nil {
		return 0, err
	}
	adminAccess := core.UserAccess{IsAdmin: true}
	executed := 0
	for _, schedule := range due {
		err := s.execute(ctx, adminAccess, schedule)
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
		return fmt.Errorf("unbekannter Elementtyp %s", schedule.ElementKind)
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
			return fmt.Errorf("publish_version ohne Versionsnummer")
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
		return fmt.Errorf("unbekannte Aktion %s", schedule.Action)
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
			return fmt.Errorf("publish_version ohne Versionsnummer")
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
		return fmt.Errorf("unbekannte Aktion %s", schedule.Action)
	}
}

// requireElementRight loads the element and checks the right on its
// path (schedule administration follows element rights).
func (s *ScheduleService) requireElementRight(ctx context.Context, access core.UserAccess, kind string, id int64, right core.PathRight) error {
	if !validScheduleKind(kind) {
		return fmt.Errorf("%w: unbekannter Elementtyp %s", core.ErrInvalid, kind)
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
