package bootstrap

import "net/url"

// RedactURL hides the password of a service URL before it is logged
// (redis://:secret@host → redis://:xxxxx@host). Unparsable values are
// not logged at all: they may hold the secret in another shape.
func RedactURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "[unparsable url]"
	}
	return parsed.Redacted()
}
