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

func validateLinkField(_ *FieldDefinition, value any) (any, string) {
	text, ok := value.(string)
	if !ok {
		return nil, "type"
	}
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 2048 {
		return nil, "type"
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
