package service_test

// Lifecycle hooks: before hooks veto mutations, after hooks observe
// them (ARCHITECTURE.md §Erweiterbarkeit). The fake runner implements
// the service's unexported hookRunner interface implicitly.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
)

// hookRecorder records hook calls and can veto one kind/action pair.
type hookRecorder struct {
	before     []hooks.Event
	after      []hooks.Event
	vetoKind   string
	vetoAction string
	vetoErr    error
	afterErr   error
}

func (r *hookRecorder) RunBefore(ctx context.Context, event hooks.Event) error {
	r.before = append(r.before, event)
	if r.vetoErr != nil && event.Kind == r.vetoKind && event.Action == r.vetoAction {
		return r.vetoErr
	}
	return nil
}

func (r *hookRecorder) RunAfter(ctx context.Context, event hooks.Event) {
	r.after = append(r.after, event)
}

func TestDocumentHooksObserveCreateSaveAndDelete(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	recorder := &hookRecorder{}
	documents.SetHooks(recorder)
	ctx := t.Context()

	document := mustDocument(t, documents, siteID, userID, nil, "hooked", core.DocumentTypeDocument)
	if len(recorder.before) != 1 || len(recorder.after) != 1 {
		t.Fatalf("create hook calls: %d before / %d after, want 1/1", len(recorder.before), len(recorder.after))
	}
	if recorder.before[0].Kind != hooks.KindDocument || recorder.before[0].Action != hooks.ActionCreate {
		t.Fatalf("before event %v/%v", recorder.before[0].Kind, recorder.before[0].Action)
	}
	if recorder.after[0].ID != document.ID || recorder.after[0].Path != document.Path {
		t.Fatalf("after event %+v, want id %d path %s", recorder.after[0], document.ID, document.Path)
	}
	if recorder.after[0].UserID != userID {
		t.Fatalf("after event user %d, want %d", recorder.after[0].UserID, userID)
	}

	recorder.before = nil
	recorder.after = nil
	if _, err := documents.UpdateSettings(ctx, adminAccess(), document.ID, core.Document{NavName: "Hooked"}); err != nil {
		t.Fatalf("update settings: %v", err)
	}
	if len(recorder.before) != 1 || recorder.before[0].Action != hooks.ActionSave {
		t.Fatalf("save before events %v", recorder.before)
	}
	if len(recorder.after) != 1 || recorder.after[0].Action != hooks.ActionSave {
		t.Fatalf("save after events %v", recorder.after)
	}

	recorder.before = nil
	recorder.after = nil
	if err := documents.Delete(ctx, adminAccess(), document.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(recorder.before) != 1 || recorder.before[0].Action != hooks.ActionDelete {
		t.Fatalf("delete before events %v", recorder.before)
	}
	if len(recorder.after) != 1 || recorder.after[0].Path != document.Path {
		t.Fatalf("delete after events %v", recorder.after)
	}
}

func TestDocumentBeforeHookVetoesPublish(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	ctx := t.Context()
	document := mustDocument(t, documents, siteID, userID, nil, "vetoed", core.DocumentTypeDocument)

	vetoErr := errors.New("no publishing today")
	documents.SetHooks(&hookRecorder{vetoKind: hooks.KindDocument, vetoAction: hooks.ActionPublish, vetoErr: vetoErr})
	if _, err := documents.Publish(ctx, adminAccess(), userID, document.ID, nil); !errors.Is(err, vetoErr) {
		t.Fatalf("publish = %v, want veto error", err)
	}
	still, err := documents.Get(ctx, adminAccess(), document.ID)
	if err != nil {
		t.Fatalf("get after veto: %v", err)
	}
	if still.Published {
		t.Fatal("document published despite veto")
	}

	// Without the veto hook the publish succeeds.
	documents.SetHooks(&hookRecorder{})
	if _, err := documents.Publish(ctx, adminAccess(), userID, document.ID, nil); err != nil {
		t.Fatalf("publish without veto: %v", err)
	}
}

func TestObjectBeforeHookVetoesSave(t *testing.T) {
	f := newFixtures(t)
	mustClass(t, f, "NewsArticle", newsClassDefinition)

	recorder := &hookRecorder{}
	f.objects.SetHooks(recorder)
	object := mustCreateObject(t, f, "hooked", "NewsArticle", `{"title": {"de": "Hallo"}, "date": "2026-12-03"}`)
	if len(recorder.before) != 1 || recorder.before[0].Action != hooks.ActionCreate {
		t.Fatalf("create before events %v", recorder.before)
	}
	if len(recorder.after) != 1 || recorder.after[0].ID != object.ID || recorder.after[0].Path != object.Path {
		t.Fatalf("create after events %v", recorder.after)
	}

	vetoErr := errors.New("no saving today")
	f.objects.SetHooks(&hookRecorder{vetoKind: hooks.KindObject, vetoAction: hooks.ActionSave, vetoErr: vetoErr})
	_, err := f.objects.Save(f.db.Ctx, adminAccess(), f.userID, object.ID,
		jsonMap(t, `{"title": {"de": "Neu"}, "date": "2026-12-03"}`), 1, nil)
	if !errors.Is(err, vetoErr) {
		t.Fatalf("save = %v, want veto error", err)
	}
	versions, err := f.objects.History(f.db.Ctx, adminAccess(), object.ID)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(versions) != 1 {
		t.Fatalf("version count after veto %d, want 1", len(versions))
	}
}

func TestObjectAfterHookFailureDoesNotFailMutation(t *testing.T) {
	f := newFixtures(t)
	mustClass(t, f, "NewsArticle", newsClassDefinition)
	object := mustCreateObject(t, f, "observer", "NewsArticle", `{"title": {"de": "Hallo"}, "date": "2026-12-03"}`)

	observer := &hookRecorder{afterErr: errors.New("observer broke")}
	// The veto fields stay empty: the observer may not veto.
	f.objects.SetHooks(observer)
	if _, err := f.objects.Save(f.db.Ctx, adminAccess(), f.userID, object.ID,
		jsonMap(t, `{"title": {"de": "Neu"}, "date": "2026-12-03"}`), 1, nil); err != nil {
		t.Fatalf("save with failing observer: %v", err)
	}
	if len(observer.after) != 1 || observer.after[0].Action != hooks.ActionSave {
		t.Fatalf("observer calls %v", observer.after)
	}
}

func TestObjectAfterHookObservesCreate(t *testing.T) {
	f := newFixtures(t)
	mustClass(t, f, "NewsArticle", newsClassDefinition)

	recorder := &hookRecorder{}
	f.objects.SetHooks(recorder)
	object := mustCreateObject(t, f, "observed", "NewsArticle", `{"title": {"de": "Hallo"}, "date": "2026-12-03"}`)
	if len(recorder.before) != 1 || recorder.before[0].Kind != hooks.KindObject || recorder.before[0].Action != hooks.ActionCreate {
		t.Fatalf("before events %v", recorder.before)
	}
	if len(recorder.after) != 1 || recorder.after[0].ID != object.ID || recorder.after[0].Path != object.Path {
		t.Fatalf("after events %v, want id %d path %s", recorder.after, object.ID, object.Path)
	}
	if recorder.after[0].UserID != f.userID {
		t.Fatalf("after event user %d, want %d", recorder.after[0].UserID, f.userID)
	}
}

// Every way to save an object names the changed fields, so an observer
// can react to one of them.
func TestObjectAfterHookNamesChangedFields(t *testing.T) {
	f := newFixtures(t)
	mustClass(t, f, "NewsArticle", newsClassDefinition)
	object := mustCreateObject(t, f, "changed", "NewsArticle", `{"title": {"de": "Hallo"}, "date": "2026-12-03"}`)
	recorder := &hookRecorder{}
	f.objects.SetHooks(recorder)

	saves := map[string]struct {
		save func() error
		want string
	}{
		"1 system": {func() error {
			_, err := f.objects.UpdateSystemObject(f.db.Ctx, object.ID, jsonMap(t, `{"title": {"de": "Hallo"}, "date": "2026-12-04"}`))
			return err
		}, "[date]"},
		"2 patch": {func() error {
			_, err := f.objects.Patch(f.db.Ctx, adminAccess(), f.userID, object.ID, jsonMap(t, `{"title": {"de": "Neu"}}`), 0)
			return err
		}, "[title]"},
		"3 restore": {func() error {
			_, err := f.objects.Restore(f.db.Ctx, adminAccess(), f.userID, object.ID, 1)
			return err
		}, "[date title]"},
	}
	for _, name := range slices.Sorted(maps.Keys(saves)) {
		recorder.after = nil
		if err := saves[name].save(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(recorder.after) != 1 || fmt.Sprint(recorder.after[0].Data["changes"]) != saves[name].want {
			t.Errorf("%s: events %v, want changes %s", name, recorder.after, saves[name].want)
		}
	}
}
