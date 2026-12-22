package service_test

// DB tests for notifications (inbox isolation, broadcast, ownership)
// and the workflow state machine (definition parsing, transitions).

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func newNotificationsService(t *testing.T) (*service.NotificationsService, context.Context, map[int64]int64) {
	t.Helper()
	db := dbtest.New(t)
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	userIDs := map[int64]int64{}
	for index, name := range []string{"alice", "bob", "carol"} {
		user, err := auth.CreateUser(db.Ctx, name, name+"@example.com", "Korrekt-Pferd-42-Batterie!", name, false)
		if err != nil {
			t.Fatalf("create user: %v", err)
		}
		userIDs[int64(index+1)] = user.ID
	}
	return service.NewNotificationsService(store.NewNotifications(db.Queries())), db.Ctx, userIDs
}

func TestNotificationsListOwnAndBroadcastsOnly(t *testing.T) {
	notifications, ctx, userIDs := newNotificationsService(t)
	if _, err := notifications.Notify(ctx, userIDs[1], "Für Alice", "body", "system"); err != nil {
		t.Fatalf("notify: %v", err)
	}
	if _, err := notifications.Notify(ctx, userIDs[2], "Für Bob", "body", "system"); err != nil {
		t.Fatalf("notify: %v", err)
	}
	if _, err := notifications.Notify(ctx, 0, "Broadcast", "body", "system"); err != nil {
		t.Fatalf("notify: %v", err)
	}
	own, err := notifications.List(ctx, core.UserAccess{UserID: userIDs[1]})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(own) != 2 {
		t.Fatalf("alice sees %d entries, want 2 (own + broadcast)", len(own))
	}
	for _, entry := range own {
		if entry.UserID != nil && *entry.UserID == userIDs[2] {
			t.Fatalf("alice sees bob's entry")
		}
	}
}

func TestNotificationsUnreadAndOwnership(t *testing.T) {
	notifications, ctx, userIDs := newNotificationsService(t)
	created, err := notifications.Notify(ctx, userIDs[1], "Job fertig", "body", "job")
	if err != nil {
		t.Fatalf("notify: %v", err)
	}
	count, err := notifications.UnreadCount(ctx, core.UserAccess{UserID: userIDs[1]})
	if err != nil || count != 1 {
		t.Fatalf("unread = %d, %v; want 1", count, err)
	}
	// A foreign user cannot mark or delete it.
	if err := notifications.MarkRead(ctx, core.UserAccess{UserID: userIDs[2]}, created.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("foreign mark read = %v, want ErrNotFound", err)
	}
	if err := notifications.Delete(ctx, core.UserAccess{UserID: userIDs[2]}, created.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("foreign delete = %v, want ErrNotFound", err)
	}
	// The owner can.
	if err := notifications.MarkRead(ctx, core.UserAccess{UserID: userIDs[1]}, created.ID); err != nil {
		t.Fatalf("mark read: %v", err)
	}
	count, err = notifications.UnreadCount(ctx, core.UserAccess{UserID: userIDs[1]})
	if err != nil || count != 0 {
		t.Fatalf("unread after read = %d, %v; want 0", count, err)
	}
}

func TestNotificationsTitleRequired(t *testing.T) {
	notifications, ctx, userIDs := newNotificationsService(t)
	if _, err := notifications.Notify(ctx, userIDs[1], "  ", "body", "system"); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("empty title = %v, want ErrInvalid", err)
	}
}

// workflowFixture writes a definitions file and builds the service.
func workflowFixture(t *testing.T, document string) (*service.WorkflowService, context.Context, int64) {
	t.Helper()
	db := dbtest.New(t)
	path := filepath.Join(t.TempDir(), "workflows.json")
	if document != "" {
		if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
			t.Fatalf("write fixture: %v", err)
		}
	}
	definitions, err := service.LoadWorkflowDefinitions(path)
	if err != nil {
		t.Fatalf("load definitions: %v", err)
	}
	states := store.NewWorkflowStates(db.Queries())
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "workflow-admin", "workflow@example.com", "Korrekt-Pferd-42-Batterie!", "Workflow Admin", true)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return service.NewWorkflowService(states, definitions), db.Ctx, user.ID
}

const workflowJSON = `{
  "workflows": {
    "publishing": {
      "label": "Veröffentlichung",
      "initial_place": "draft",
      "places": {"draft": "Entwurf", "review": "Review", "published": "Veröffentlicht"},
      "transitions": [
        {"from": "draft", "to": "review", "label": "Vorlegen"},
        {"from": "review", "to": "published", "label": "Freigeben"}
      ],
      "element_kinds": ["object"]
    }
  }
}`

func TestWorkflowMissingFileIsEmpty(t *testing.T) {
	definitions, err := service.LoadWorkflowDefinitions(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatalf("missing file = %v, want empty list", err)
	}
	if len(definitions) != 0 {
		t.Fatalf("definitions = %v, want empty", definitions)
	}
}

func TestWorkflowStateFallsBackToInitialPlace(t *testing.T) {
	workflows, ctx, _ := workflowFixture(t, workflowJSON)
	state, err := workflows.State(ctx, adminAccess(), "object", "publishing", 42)
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if state.Place != "draft" || state.PlaceLabel != "Entwurf" {
		t.Fatalf("place = %q (%q), want draft/Entwurf", state.Place, state.PlaceLabel)
	}
}

func TestWorkflowTransitionRules(t *testing.T) {
	workflows, ctx, userID := workflowFixture(t, workflowJSON)
	access := adminAccess()
	// draft → published is not a transition (fresh element 43).
	if _, err := workflows.Transition(ctx, access, userID, "object", "publishing", 43, "/x", "published"); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("illegal transition = %v, want ErrConflict", err)
	}
	// draft → review is allowed.
	first, err := workflows.Transition(ctx, access, userID, "object", "publishing", 42, "/x", "review")
	if err != nil {
		t.Fatalf("transition draft→review: %v", err)
	}
	if first.Place != "review" {
		t.Fatalf("place = %q, want review", first.Place)
	}
	// review → published works.
	second, err := workflows.Transition(ctx, access, userID, "object", "publishing", 42, "/x", "published")
	if err != nil {
		t.Fatalf("transition review→published: %v", err)
	}
	if second.Place != "published" {
		t.Fatalf("place = %q, want published", second.Place)
	}
	// Unknown workflow.
	if _, err := workflows.State(ctx, access, "object", "nope", 42); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("unknown workflow = %v, want ErrNotFound", err)
	}
	// Wrong element kind.
	if _, err := workflows.Transition(ctx, access, userID, "document", "publishing", 42, "/x", "review"); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("wrong kind = %v, want ErrConflict", err)
	}
}

func TestWorkflowDefinitionsParse(t *testing.T) {
	definitions, err := service.LoadWorkflowDefinitions(filepath.Join(t.TempDir(), "none.json"))
	if err != nil || definitions != nil {
		t.Fatalf("missing file: %v, %v", definitions, err)
	}
	// Broken JSON errors.
	path := filepath.Join(t.TempDir(), "broken.json")
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := service.LoadWorkflowDefinitions(path); err == nil {
		t.Fatalf("broken JSON accepted")
	}
	// The valid fixture parses with sorted keys and transitions.
	workflows, ctx, _ := workflowFixture(t, workflowJSON)
	list := workflows.List()
	if len(list) != 1 || list[0].Key != "publishing" || len(list[0].Transitions) != 2 {
		t.Fatalf("definitions parse: %+v", list)
	}
	if _, err := workflows.State(ctx, adminAccess(), "object", "publishing", 1); err != nil {
		t.Fatalf("state: %v", err)
	}
	_ = json.RawMessage{}
}

// A transition can ask for a stronger right than save, so editors
// cannot approve their own review.
func TestWorkflowTransitionRight(t *testing.T) {
	workflows, ctx, userID := workflowFixture(t, `{"workflows": {"publishing": {
		"label": "P", "initial_place": "review", "places": {"review": "R", "published": "P"},
		"transitions": [{"from": "review", "to": "published", "label": "ok", "right": "publish"}],
		"element_kinds": ["object"]}}}`)
	editor := core.UserAccess{UserID: userID, Workspaces: []core.WorkspaceGrant{{
		ElementType: core.ElementObject, PathPrefix: "/", Rights: core.PathRights{List: true, View: true, Save: true},
	}}}
	if _, err := workflows.Transition(ctx, editor, userID, "object", "publishing", 42, "/x", "published"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("editor approves = %v, want ErrForbidden", err)
	}
	editor.Workspaces[0].Rights.Publish = true
	if _, err := workflows.Transition(ctx, editor, userID, "object", "publishing", 42, "/x", "published"); err != nil {
		t.Fatalf("publisher approves = %v", err)
	}
	path := filepath.Join(t.TempDir(), "workflows.json")
	if err := os.WriteFile(path, []byte(`{"workflows": {"p": {"transitions": [{"from": "a", "to": "b", "right": "publsh"}]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := service.LoadWorkflowDefinitions(path); err == nil {
		t.Fatal("unknown right accepted")
	}
}
