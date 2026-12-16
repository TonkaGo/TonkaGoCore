package fields

import (
	"net/url"
	"strings"
)

// FieldLink is a link target: an absolute http(s) URL, a
// site-relative path ("/…"), or an internal reference path
// ("/document/<id>" style; the legacy "/_tonkago/document/<id>"
// form still resolves). The studio renders it with
// the URL input plus the internal element selector.
const FieldLink FieldType = "link"

// IsContactLink reports whether text is a valid mailto: or tel: target.
// Both must be free of whitespace; mailto needs an @ in the address.
// fax: is not a URI scheme, so faxes are stored as tel: links.
func IsContactLink(text string) bool {
	lower := strings.ToLower(text)
	var rest string
	switch {
	case strings.HasPrefix(lower, "mailto:"):
		rest = text[len("mailto:"):]
		if !strings.Contains(rest, "@") {
			return false
		}
	case strings.HasPrefix(lower, "tel:"):
		rest = text[len("tel:"):]
	default:
		return false
	}
	return rest != "" && !strings.ContainsAny(rest, " \t\r\n")
}

func validateLinkField(_ *FieldDefinition, value any) (any, string) {
	text, ok := value.(string)
	if !ok {
		return nil, "type"
	}
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 2048 {
		return nil, "type"
	}
	if IsContactLink(text) {
		return text, ""
	}
	if strings.HasPrefix(text, "/") {
		if strings.ContainsAny(text, " \t\n\r") {
			return nil, "type"
		}
		if parsed, err := url.Parse(text); err != nil || parsed.Scheme != "" {
			return nil, "type"
		}
		return text, ""
	}
	parsed, err := url.Parse(text)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, "type"
	}
	return text, ""
}
