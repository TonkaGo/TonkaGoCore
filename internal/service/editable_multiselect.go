package service

import (
	"encoding/json"
	"fmt"

	"github.com/tonkago/tonkago/internal/core"
)

// ValidateMultiselectEditable validates the stored shape, not membership in
// template-provided stores: those stores are not trusted server-side metadata.
// Call it for core/multiselect in every document save, publish and restore path.
func ValidateMultiselectEditable(editable core.DocumentEditable) error {
	var data map[string]any
	if err := json.Unmarshal(normalizeEditableData(editable.Data), &data); err != nil {
		return fmt.Errorf("%w: Multiselect %q enthält ungültige Daten", core.ErrInvalid, editable.Name)
	}
	values, ok := data["values"].([]any)
	if !ok {
		return fmt.Errorf("%w: Multiselect %q benötigt ein Array von Zeichenketten", core.ErrInvalid, editable.Name)
	}
	for _, value := range values {
		if _, ok := value.(string); !ok {
			return fmt.Errorf("%w: Multiselect %q benötigt ein Array von Zeichenketten", core.ErrInvalid, editable.Name)
		}
	}
	return nil
}
