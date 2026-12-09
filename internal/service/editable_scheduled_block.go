package service

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/tonkago/tonkago/internal/core"
)

func validateScheduledBlockEditable(editable core.DocumentEditable) error {
	if editable.Type != "block" {
		return nil
	}
	raw := normalizeEditableData(editable.Data)
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(raw, &data); err != nil {
		return fmt.Errorf("%w: Block-Editable %q enthält ungültige Daten", core.ErrInvalid, editable.Name)
	}
	var bricks []map[string]json.RawMessage
	if rawBricks, exists := data["bricks"]; exists {
		if err := json.Unmarshal(rawBricks, &bricks); err != nil {
			return fmt.Errorf("%w: Block-Editable %q benötigt eine Blockliste", core.ErrInvalid, editable.Name)
		}
	}
	for index, brick := range bricks {
		start, err := scheduledBoundary(brick["visible_from"])
		if err != nil {
			return fmt.Errorf("%w: Zeitplan in %q, Block %d: %v", core.ErrInvalid, editable.Name, index+1, err)
		}
		end, err := scheduledBoundary(brick["visible_until"])
		if err != nil {
			return fmt.Errorf("%w: Zeitplan in %q, Block %d: %v", core.ErrInvalid, editable.Name, index+1, err)
		}
		if _, err := core.NewBlockSchedule(start, end); err != nil {
			return fmt.Errorf("%w: Zeitplan in %q, Block %d: %v", core.ErrInvalid, editable.Name, index+1, err)
		}
	}
	return nil
}

func scheduledBoundary(raw json.RawMessage) (*string, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil, nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, fmt.Errorf("zeitpunkt muss ein RFC3339-String sein")
	}
	if value == "" {
		return nil, nil
	}
	return &value, nil
}
