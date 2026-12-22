package fields

import "github.com/TonkaGo/TonkaGoCore/internal/core/htmlsan"

// FieldWysiwyg is a rich text field; the validator enforces the string
// type and sanitizes the HTML with the shared allowlist (script,
// handler and unsafe URL content never reach the store).
const FieldWysiwyg FieldType = "wysiwyg"

func validateWysiwygField(field *FieldDefinition, value any) (any, string) {
	normalized, code := validateTextField(field, value)
	if code != "" {
		return normalized, code
	}
	if text, ok := normalized.(string); ok {
		return htmlsan.Sanitize(text), ""
	}
	return normalized, ""
}
