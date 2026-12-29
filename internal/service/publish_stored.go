package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// requireStoredEditables lets a caller with the publish right but
// without the save right publish only what is already stored: the
// working draft, or the live state when there is no draft. Any other
// content needs the save right.
func (s *DocumentService) requireStoredEditables(ctx context.Context, id int64, editables []core.DocumentEditable) error {
	draft, err := s.documents.ListEditablesDraft(ctx, id)
	if err != nil {
		return err
	}
	if sameEditables(editables, draft) {
		return nil
	}
	live, err := s.documents.ListEditablesLive(ctx, id)
	if err != nil {
		return err
	}
	if sameEditables(editables, live) {
		return nil
	}
	return fmt.Errorf("%w: publishing changed content requires the save permission", core.ErrForbidden)
}

// sameEditables compares two editable sets by name, type and canonical
// JSON value (key order and encoding variants do not count as a change).
// The type is compared too, so a publish-only caller cannot slip in a
// different editable type for the same name and data (it changes how the
// content is sanitized and rendered), and duplicate names are rejected,
// so a list that collapses in a map but still reaches the later
// processing is never treated as equal to the stored, single-entry set.
func sameEditables(a, b []core.DocumentEditable) bool {
	canonical := func(list []core.DocumentEditable) (map[string][]byte, bool) {
		out := make(map[string][]byte, len(list))
		for _, editable := range list {
			if _, exists := out[editable.Name]; exists {
				return nil, false
			}
			var value any
			if err := json.Unmarshal(normalizeEditableData(editable.Data), &value); err != nil {
				return nil, false
			}
			encoded, err := json.Marshal([]any{editable.Type, value})
			if err != nil {
				return nil, false
			}
			out[editable.Name] = encoded
		}
		return out, true
	}
	left, okLeft := canonical(a)
	right, okRight := canonical(b)
	if !okLeft || !okRight || len(left) != len(right) {
		return false
	}
	for name, value := range left {
		other, ok := right[name]
		if !ok || !bytes.Equal(value, other) {
			return false
		}
	}
	return true
}
