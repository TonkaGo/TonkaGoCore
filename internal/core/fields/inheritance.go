package fields

import "fmt"

// ResolveInheritedData combines a parent's effective values with a child's
// explicit overrides. Localized fields inherit separately for each language.
// Neither input map is modified.
func ResolveInheritedData(definition ClassDefinition, parent, overrides map[string]any) (map[string]any, error) {
	result := make(map[string]any, len(parent)+len(overrides))
	for key, value := range parent {
		result[key] = value
	}
	for key, value := range overrides {
		result[key] = value
	}

	for _, field := range definition.Fields {
		if !field.Localized {
			continue
		}
		childValue, overridden := overrides[field.Name]
		if !overridden || childValue == nil {
			continue
		}
		child, ok := childValue.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("localized override %q must be an object", field.Name)
		}
		parentValue, exists := parent[field.Name]
		merged := make(map[string]any, len(child))
		if exists && parentValue != nil {
			inherited, ok := parentValue.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("localized parent field %q must be an object", field.Name)
			}
			for language, value := range inherited {
				merged[language] = value
			}
		}
		for language, value := range child {
			merged[language] = value
		}
		result[field.Name] = merged
	}
	return result, nil
}

// ValidateInheritedObjectData validates effective values while retaining only
// the child's normalized overrides for storage. Explicit nulls remain
// overrides even though ordinary object validation omits them.
func ValidateInheritedObjectData(definition ClassDefinition, parent, overrides map[string]any, languages []string) (map[string]any, map[string]any, error) {
	return validateInheritedObjectData(definition, parent, overrides, languages, true)
}

// ValidateDraftInheritedObjectData is ValidateInheritedObjectData without
// the required-field checks: incomplete inheriting drafts may be saved;
// publishing runs the required-enforcing variant.
func ValidateDraftInheritedObjectData(definition ClassDefinition, parent, overrides map[string]any, languages []string) (map[string]any, map[string]any, error) {
	return validateInheritedObjectData(definition, parent, overrides, languages, false)
}

func validateInheritedObjectData(definition ClassDefinition, parent, overrides map[string]any, languages []string, enforceRequired bool) (map[string]any, map[string]any, error) {
	effective, err := ResolveInheritedData(definition, parent, overrides)
	if err != nil {
		return nil, nil, err
	}
	validated, err := validateObjectData(definition, effective, languages, enforceRequired)
	if err != nil {
		return nil, nil, err
	}
	normalized := validated.(map[string]any)
	own := make(map[string]any, len(overrides))
	for key, value := range overrides {
		if value == nil {
			own[key] = nil
			continue
		}
		field := definition.Field(key)
		if !field.Localized {
			own[key] = normalized[key]
			continue
		}
		rawValues := value.(map[string]any)
		normalizedValues, _ := normalized[key].(map[string]any)
		ownValues := make(map[string]any, len(rawValues))
		for language, rawValue := range rawValues {
			if rawValue == nil {
				ownValues[language] = nil
			} else {
				ownValues[language] = normalizedValues[language]
			}
		}
		own[key] = ownValues
	}
	return normalized, own, nil
}
