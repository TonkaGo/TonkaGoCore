package tonkago

import "net/url"

// redactURL hides the password of a service URL before it is logged
// (redis://:secret@host → redis://:xxxxx@host). Unparsable values are
// not logged at all: they may hold the secret in another shape.
func redactURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "[unparsable url]"
	}
	return parsed.Redacted()
}
