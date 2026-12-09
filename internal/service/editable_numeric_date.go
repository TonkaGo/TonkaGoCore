package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/tonkago/tonkago/internal/core"
)

const (
	EditableTypeNumeric = "core/numeric"
	EditableTypeDate    = "core/date"
)

// ValidateNumericDateEditable validates the storage shape, not template options.
// Template options are not trustworthy when submitted by the editor.
func ValidateNumericDateEditable(editable core.DocumentEditable) error {
	if editable.Type != EditableTypeNumeric && editable.Type != EditableTypeDate {
		return nil
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(normalizeEditableData(editable.Data), &data); err != nil || data == nil || len(data) != 1 {
		return fmt.Errorf("%w: Editable %q benötigt ein Objekt mit value", core.ErrInvalid, editable.Name)
	}
	raw, exists := data["value"]
	if !exists {
		return fmt.Errorf("%w: Editable %q benötigt value", core.ErrInvalid, editable.Name)
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil
	}
	if editable.Type == EditableTypeNumeric {
		var number float64
		if err := json.Unmarshal(raw, &number); err != nil || math.IsInf(number, 0) || math.IsNaN(number) {
			return fmt.Errorf("%w: Numeric %q benötigt eine endliche Zahl oder null", core.ErrInvalid, editable.Name)
		}
		return nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil || len(value) != 10 {
		return fmt.Errorf("%w: Date %q benötigt ein Datum YYYY-MM-DD oder null", core.ErrInvalid, editable.Name)
	}
	date, err := time.Parse("2006-01-02", value)
	if err != nil || date.Year() == 0 || date.Format("2006-01-02") != value {
		return fmt.Errorf("%w: Date %q enthält ein ungültiges Datum", core.ErrInvalid, editable.Name)
	}
	return nil
}
