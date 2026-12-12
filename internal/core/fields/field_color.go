package fields

import (
	"regexp"
	"strings"
)

// FieldColor is an RGBA colour stored as CSS rgba() text
// (ReferenceCMS RgbaColor convention), e.g. "rgba(184, 104, 40, 1)".
const FieldColor FieldType = "color"

var rgbaPattern = regexp.MustCompile(`^rgba\(\s*(\d{1,3})\s*,\s*(\d{1,3})\s*,\s*(\d{1,3})\s*,\s*(0|1|0\.\d+)\s*\)$`)

func validateColorField(_ *FieldDefinition, value any) (any, string) {
	text, ok := value.(string)
	if !ok {
		return nil, "type"
	}
	if !rgbaPattern.MatchString(strings.TrimSpace(text)) {
		return nil, "type"
	}
	return strings.TrimSpace(text), ""
}
