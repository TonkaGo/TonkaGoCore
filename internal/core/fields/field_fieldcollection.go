package fields

import "slices"

// FieldCollection holds multiple entries of named field sets (ReferenceCMS
// field collections): the field options list the allowed collection
// keys, each value entry is {"type": <key>, "data": {<fields>}}. The
// embedded data is validated against the collection definitions by the
// object service; this validator enforces the shape.
const FieldCollection FieldType = "fieldcollection"

func validateCollectionField(field *FieldDefinition, value any) (any, string) {
	entries, ok := value.([]any)
	if !ok {
		return nil, "type"
	}
	normalized := make([]any, 0, len(entries))
	for _, entry := range entries {
		object, ok := entry.(map[string]any)
		if !ok {
			return nil, "type"
		}
		entryType, ok := object["type"].(string)
		if !ok || entryType == "" {
			return nil, "option"
		}
		if len(field.Options) > 0 && !slices.Contains(field.Options, entryType) {
			return nil, "option"
		}
		data, present := object["data"]
		if !present || data == nil {
			data = map[string]any{}
		}
		if _, ok := data.(map[string]any); !ok {
			return nil, "type"
		}
		normalized = append(normalized, map[string]any{"type": entryType, "data": data})
	}
	return normalized, ""
}
