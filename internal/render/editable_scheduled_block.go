package render

import (
	"github.com/tonkago/tonkago/internal/core"
)

func HasScheduledBlocks(editables []core.DocumentEditable) bool {
	for _, editable := range editables {
		if editable.Type != "block" {
			continue
		}
		data := decodeEditableJSON(editable.Data)
		bricks, _ := data["bricks"].([]any)
		for _, rawBrick := range bricks {
			brick, _ := rawBrick.(map[string]any)
			if value, _ := brick["visible_from"].(string); value != "" {
				return true
			}
			if value, _ := brick["visible_until"].(string); value != "" {
				return true
			}
		}
	}
	return false
}
