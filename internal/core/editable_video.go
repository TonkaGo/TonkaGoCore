package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

const EditableTypeVideo = "core/video"

// VideoEditableAssetID reads an empty or canonical positive asset ID from a
// video editable value. Stored values may be JSON objects or JSON-encoded
// objects, as produced by older editable serialization paths.
func VideoEditableAssetID(raw json.RawMessage) (string, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return "", nil
	}

	var encoded string
	if json.Unmarshal(raw, &encoded) == nil {
		raw = bytes.TrimSpace([]byte(encoded))
		if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
			return "", nil
		}
	}

	var data map[string]json.RawMessage
	if err := json.Unmarshal(raw, &data); err != nil || len(data) != 1 {
		return "", fmt.Errorf("expected an object containing asset_id")
	}
	value, ok := data["asset_id"]
	if !ok {
		return "", fmt.Errorf("expected an object containing asset_id")
	}
	if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
		return "", nil
	}
	var id string
	if err := json.Unmarshal(value, &id); err != nil {
		return "", fmt.Errorf("asset_id must be a string")
	}
	if id == "" {
		return "", nil
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n <= 0 || strconv.FormatInt(n, 10) != id {
		return "", fmt.Errorf("asset_id must be a positive canonical integer")
	}
	return id, nil
}
