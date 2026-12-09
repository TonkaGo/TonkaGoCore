package render

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/editables"
)

func TestScheduledBlockVisibilityAndEditMode(t *testing.T) {
	dir := t.TempDir()
	brickDir := filepath.Join(dir, "notice")
	if err := os.MkdirAll(brickDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(brickDir, "brick.json"), []byte(`{"key":"notice","fields":[{"name":"label","type":"input"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(brickDir, "render.html"), []byte(`<strong>scheduled notice {{.label}}</strong>`), 0o644); err != nil {
		t.Fatal(err)
	}
	registry, err := editables.LoadAreaBricks(dir)
	if err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	editable := row("areas:campaign", "block", map[string]any{"bricks": []any{
		map[string]any{"id": "future", "type": "notice", "data": map[string]any{"label": "Test"}, "visible_from": future},
	}})

	publicView := NewDocumentView(context.Background(), []core.DocumentEditable{editable}, registry, nil, nil, false, nil)
	output, err := publicView.ScheduledBlock("campaign")
	if err != nil || strings.Contains(string(output), "scheduled notice") {
		t.Fatalf("future block rendered: %q, %v", output, err)
	}
	areaOutput, err := publicView.Area("campaign")
	if err != nil || !strings.Contains(string(areaOutput), "scheduled notice") {
		t.Fatalf("ordinary area unexpectedly applied schedule: %q, %v", areaOutput, err)
	}

	editorView := NewDocumentView(context.Background(), []core.DocumentEditable{editable}, registry, nil, nil, true, nil)
	editorOutput, err := editorView.ScheduledBlock("campaign")
	if err != nil || !strings.Contains(string(editorOutput), "scheduled notice") ||
		!strings.Contains(string(editorOutput), `data-tonkago-scheduled-block="true"`) ||
		!strings.Contains(string(editorOutput), `data-visible-from="`+future+`"`) {
		t.Fatalf("scheduled editor view: %q, %v", editorOutput, err)
	}

	editable.Data = json.RawMessage(`{"bricks":[{"type":"notice","data":{},"visible_from":"bad"}]}`)
	editorView = NewDocumentView(context.Background(), []core.DocumentEditable{editable}, registry, nil, nil, true, nil)
	if _, err := editorView.ScheduledBlock("campaign"); err == nil {
		t.Fatal("invalid schedule must fail")
	}
}
