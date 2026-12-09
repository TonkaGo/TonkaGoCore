package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
)

// EditableTypeBlock identifies repeated document block groups.
const EditableTypeBlock = "core/block"

// MaxDocumentBlockItems bounds the number of repeated entries in one group.
const MaxDocumentBlockItems = 50

var blockItemIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

type blockEditableData struct {
	Items []string `json:"items"`
}

// ParseBlockEditableData validates and returns the stable item IDs in a group.
func ParseBlockEditableData(raw []byte) ([]string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var inner string
		if err := json.Unmarshal(trimmed, &inner); err != nil {
			return nil, fmt.Errorf("invalid encoded block data")
		}
		raw = []byte(inner)
	}
	if len(raw) > 16*1024 || !json.Valid(raw) {
		return nil, fmt.Errorf("invalid block data")
	}
	var data blockEditableData
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&data); err != nil || data.Items == nil || len(data.Items) > MaxDocumentBlockItems {
		return nil, fmt.Errorf("invalid block items")
	}
	if decoder.Decode(new(any)) == nil {
		return nil, fmt.Errorf("trailing block data")
	}
	seen := make(map[string]bool, len(data.Items))
	for _, id := range data.Items {
		if !blockItemIDPattern.MatchString(id) || seen[id] {
			return nil, fmt.Errorf("invalid or duplicate block item ID")
		}
		seen[id] = true
	}
	return data.Items, nil
}
