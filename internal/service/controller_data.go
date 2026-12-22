package service

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// ControllerEditableData decodes a document's editables for page and
// form controllers: a name -> data map (JSON numbers preserved) plus
// the ordered area bricks with their decoded data (fields and
// settings merged, as stored).
func ControllerEditableData(editables []core.DocumentEditable) (map[string]any, []site.BrickInstance) {
	values := make(map[string]any, len(editables))
	var bricks []site.BrickInstance
	for _, editable := range editables {
		values[editable.Name] = decodeEditableData(editable.Data)
		if !strings.HasPrefix(editable.Name, "areas:") {
			continue
		}
		area := strings.TrimPrefix(editable.Name, "areas:")
		var parsed struct {
			Bricks []struct {
				ID   string                     `json:"id"`
				Type string                     `json:"type"`
				Data map[string]json.RawMessage `json:"data"`
			} `json:"bricks"`
		}
		if err := json.Unmarshal(normalizeEditableData(editable.Data), &parsed); err != nil {
			continue
		}
		for _, brick := range parsed.Bricks {
			data := make(map[string]any, len(brick.Data))
			for key, raw := range brick.Data {
				decoder := json.NewDecoder(bytes.NewReader(raw))
				decoder.UseNumber()
				var value any
				if err := decoder.Decode(&value); err == nil {
					data[key] = value
				}
			}
			bricks = append(bricks, site.BrickInstance{ID: brick.ID, Type: brick.Type, Area: area, Data: data})
		}
	}
	return values, bricks
}
