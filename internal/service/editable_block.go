package service

import (
	"fmt"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
)

func pruneInactiveBlockEditables(editables []core.DocumentEditable) ([]core.DocumentEditable, error) {
	active := make(map[string]map[string]bool)
	for _, editable := range editables {
		if editable.Type != core.EditableTypeBlock {
			continue
		}
		items, err := core.ParseBlockEditableData(normalizeEditableData(editable.Data))
		if err != nil {
			return nil, fmt.Errorf("%w: Block %q enthält ungültige Daten", core.ErrInvalid, editable.Name)
		}
		active[editable.Name] = make(map[string]bool, len(items))
		for _, id := range items {
			active[editable.Name][id] = true
		}
	}
	if len(active) == 0 {
		return editables, nil
	}

	result := make([]core.DocumentEditable, 0, len(editables))
	for _, editable := range editables {
		remove := false
		for parent, ids := range active {
			prefix := parent + ":"
			if !strings.HasPrefix(editable.Name, prefix) {
				continue
			}
			itemAndField := strings.TrimPrefix(editable.Name, prefix)
			itemID, _, ok := strings.Cut(itemAndField, ".")
			if ok && !ids[itemID] {
				remove = true
				break
			}
		}
		if !remove {
			result = append(result, editable)
		}
	}
	return result, nil
}
