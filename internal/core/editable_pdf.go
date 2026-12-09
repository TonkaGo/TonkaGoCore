package core

import (
	"encoding/json"
	"fmt"
	"strconv"
)

const EditableTypePDF = "core/pdf"

// PDFEditableAssetID reads an empty or canonical positive asset ID.
func PDFEditableAssetID(raw json.RawMessage) (string, error) {
	return EditableReferenceID(raw, "asset_id")
}

// EditableReferenceID reads an empty or canonical positive ID from one field.
func EditableReferenceID(raw json.RawMessage, field string) (string, error) {
	var encoded string
	if json.Unmarshal(raw, &encoded) == nil {
		raw = json.RawMessage(encoded)
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(raw, &data); err != nil || len(data) != 1 {
		return "", fmt.Errorf("expected an object containing %s", field)
	}
	var id string
	value, ok := data[field]
	if !ok || len(value) == 0 || value[0] != '"' || json.Unmarshal(value, &id) != nil {
		return "", fmt.Errorf("%s must be a string", field)
	}
	if id == "" {
		return "", nil
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n <= 0 || strconv.FormatInt(n, 10) != id {
		return "", fmt.Errorf("%s must be a positive canonical integer", field)
	}
	return id, nil
}
