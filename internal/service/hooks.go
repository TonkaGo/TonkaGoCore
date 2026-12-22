package service

import (
	"bytes"
	"context"
	"encoding/json"
	"sort"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
)

// hookRunner runs lifecycle hooks around element mutations (wired
// after construction; every call site is nil-safe). Before hooks may
// veto the mutation, after hooks only observe (ARCHITECTURE.md
// §Erweiterbarkeit).
type hookRunner interface {
	RunBefore(ctx context.Context, event hooks.Event) error
	RunAfter(ctx context.Context, event hooks.Event)
}

func runHookBefore(runner hookRunner, ctx context.Context, kind, action string, id int64, path string, userID int64) error {
	if runner == nil {
		return nil
	}
	return runner.RunBefore(ctx, hooks.Event{Kind: kind, Action: action, ID: id, Path: path, UserID: userID})
}

func runHookAfter(runner hookRunner, ctx context.Context, kind, action string, id int64, path string, userID int64) {
	runHookAfterData(runner, ctx, kind, action, id, path, userID, nil)
}

// runHookAfterData runs the after hooks with mutation details (event
// log data: old_path, changed names).
func runHookAfterData(runner hookRunner, ctx context.Context, kind, action string, id int64, path string, userID int64, data map[string]any) {
	if runner == nil {
		return
	}
	runner.RunAfter(ctx, hooks.Event{Kind: kind, Action: action, ID: id, Path: path, UserID: userID, Data: data})
}

// maxChangedNames bounds the change list of one event.
const maxChangedNames = 50

// changedData lists the names whose JSON value differs between two
// states ({"changes": [...]}, nil without differences). Values are
// compared normalized, so key order and whitespace do not count.
func changedData(before, after map[string]any) map[string]any {
	seen := map[string]bool{}
	var names []string
	check := func(name string) {
		if seen[name] {
			return
		}
		seen[name] = true
		if !sameEventJSON(before[name], after[name]) {
			names = append(names, name)
		}
	}
	for name := range after {
		check(name)
	}
	for name := range before {
		check(name)
	}
	if len(names) == 0 {
		return nil
	}
	sort.Strings(names)
	truncated := len(names) > maxChangedNames
	if truncated {
		names = names[:maxChangedNames]
	}
	data := map[string]any{"changes": names}
	if truncated {
		data["changes_truncated"] = true
	}
	return data
}

func sameEventJSON(a, b any) bool {
	ra, errA := normalizedJSON(a)
	rb, errB := normalizedJSON(b)
	return errA == nil && errB == nil && bytes.Equal(ra, rb)
}

func normalizedJSON(value any) ([]byte, error) {
	if raw, ok := value.(json.RawMessage); ok {
		var decoded any
		if len(raw) == 0 {
			return []byte("null"), nil
		}
		if err := json.Unmarshal(raw, &decoded); err != nil {
			return nil, err
		}
		value = decoded
	}
	return json.Marshal(value)
}

// editableValues maps editables by name for changedData.
func editableValues(list []core.DocumentEditable) map[string]any {
	values := make(map[string]any, len(list))
	for _, editable := range list {
		values[editable.Name] = editable.Data
	}
	return values
}

// movedData describes a move or rename for the event log.
func movedData(oldPath, newPath string) map[string]any {
	if oldPath == newPath {
		return nil
	}
	return map[string]any{"old_path": oldPath}
}
