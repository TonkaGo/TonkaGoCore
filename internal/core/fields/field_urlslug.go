package fields

import (
	"regexp"
	"strings"
)

// FieldURLSlug is a URL slug: lower-case letters, digits and
// hyphens, no leading/trailing hyphen, at most 200 chars.
const FieldURLSlug FieldType = "urlslug"

var urlSlugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func validateURLSlugField(_ *FieldDefinition, value any) (any, string) {
	text, ok := value.(string)
	if !ok {
		return nil, "type"
	}
	text = strings.TrimSpace(text)
	if len(text) > 200 || !urlSlugPattern.MatchString(text) {
		return nil, "type"
	}
	return text, ""
}
