package render

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	editablesLoader "github.com/TonkaGo/TonkaGoCore/internal/editables"
)

// failingBrickView places a good brick, a failing one and a good one.
func failingBrickView(t *testing.T, ctx context.Context, editmode bool, action editablesLoader.BrickAction) *DocumentView {
	t.Helper()
	dir := t.TempDir()
	for key, view := range map[string]string{
		"good":   `<p>{{ .text }}</p>`,
		"broken": "<div>\n{{ .Doc.Missing }}</div>",
		"logic":  `<p>logic</p>`,
	} {
		folder := filepath.Join(dir, key)
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, content := range map[string]string{"brick.json": `{"key":"` + key + `","fields":[{"name":"text","type":"input"}]}`, "render.html": view} {
			if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	registry, err := editablesLoader.LoadAreaBricks(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	failing := "broken"
	if action != nil {
		failing = "logic"
		registry.SetActions(map[string]editablesLoader.BrickAction{"logic": action})
	}
	area := row("areas:content", "block", map[string]any{"bricks": []any{
		map[string]any{"id": "a", "type": "good", "data": map[string]any{"text": "before"}},
		map[string]any{"id": "b", "type": failing, "data": map[string]any{}},
		map[string]any{"id": "c", "type": "good", "data": map[string]any{"text": "after"}},
	}})
	return NewDocumentView(ctx, []core.DocumentEditable{area}, registry, nil, func(id, _ string) string { return id }, editmode, nil)
}

func TestFailingBrickLeavesThePageIntact(t *testing.T) {
	fails := func(err error, panics any) editablesLoader.BrickAction {
		return func(context.Context, string, map[string]any, bool, func(string, ...any) (string, error)) (map[string]any, error) {
			if panics != nil {
				panic(panics)
			}
			return nil, err
		}
	}
	for name, action := range map[string]editablesLoader.BrickAction{
		"template": nil, "action": fails(errors.New("secret cause"), nil), "panic": fails(nil, "secret cause"),
	} {
		t.Run(name, func(t *testing.T) {
			reported := false
			ctx := OnBrickAction(context.Background(), func() { reported = true })
			public, err := failingBrickView(t, ctx, false, action).area("content")
			if err != nil || !strings.Contains(string(public), "before") || !strings.Contains(string(public), "after") {
				t.Fatalf("public = %q, %v", public, err)
			}
			if strings.Contains(string(public), "cannot be shown") || strings.Count(string(public), "tonkago-brick-plain") != 2 {
				t.Fatalf("visitors see the failure: %q", public)
			}
			if !reported {
				t.Fatal("a page without its brick must not be cached")
			}
			edit, err := failingBrickView(t, context.Background(), true, action).area("content")
			if err != nil || !strings.Contains(string(edit), "before") || !strings.Contains(string(edit), "after") {
				t.Fatalf("editor = %q, %v", edit, err)
			}
			// The editor maps its controls by position: the brick keeps its place.
			if strings.Count(string(edit), "data-brick-type=") != 3 || strings.Count(string(edit), `class="tonkago-brick-error"`) != 1 {
				t.Fatalf("editor notice = %q", edit)
			}
			if strings.Contains(string(edit), "secret cause") || (name == "template") != strings.Contains(string(edit), "line 2") {
				t.Fatalf("editor detail = %q", edit)
			}
			single, err := failingBrickView(t, context.Background(), false, action).Editable().Brick(map[bool]string{true: "broken", false: "logic"}[action == nil], nil)
			if err != nil || single != "" {
				t.Fatalf("single brick = %q, %v", single, err)
			}
			mail := failingBrickView(t, FailOnBrickError(context.Background()), false, action)
			if _, err := mail.area("content"); err == nil {
				t.Fatal("a mail must not be sent without its brick")
			}
		})
	}
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := failingBrickView(t, ended, false, nil).area("content"); err == nil {
		t.Fatal("an ended request must stop the render")
	}
}

func TestBrickKnowsEditmode(t *testing.T) {
	for _, editmode := range []bool{true, false} {
		if (&BrickDocumentView{view: testView(t, nil, editmode)}).Editmode() != editmode {
			t.Fatalf("editmode %v", editmode)
		}
	}
}
