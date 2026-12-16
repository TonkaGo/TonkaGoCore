package core

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// ContentReference is one internal link found in a document editable:
// the editable it sits in and the document or asset it points at.
type ContentReference struct {
	FieldName  string
	TargetType string
	TargetID   int64
}

// internalRefPattern matches the stored link forms:
//   - "document:12" / "asset:7" (canonical link value and data-ref)
//   - "/document/12", "/_tonkago/document/12", "/asset/7" (legacy paths,
//     found by the one-time migration)
var internalRefPattern = regexp.MustCompile(`^(?:(document|asset):|/(?:_tonkago/)?(document|asset)/)(\d+)$`)

// htmlRefPattern finds internal references in rich-text markup: the
// data-ref attribute and href values.
var htmlRefPattern = regexp.MustCompile(`(?:data-ref|href)="((?:document|asset):\d+|/(?:_tonkago/)?(?:document|asset)/\d+)"`)

// ExtractContentReferences returns the distinct internal references of
// the editables, in a stable order.
func ExtractContentReferences(editables []DocumentEditable) []ContentReference {
	seen := make(map[ContentReference]struct{})
	var out []ContentReference
	add := func(field, text string) {
		match := internalRefPattern.FindStringSubmatch(strings.TrimSpace(text))
		if match == nil {
			return
		}
		kind := match[1]
		if kind == "" {
			kind = match[2]
		}
		id, err := strconv.ParseInt(match[3], 10, 64)
		if err != nil || id <= 0 {
			return
		}
		ref := ContentReference{FieldName: field, TargetType: kind, TargetID: id}
		if _, dup := seen[ref]; !dup {
			seen[ref] = struct{}{}
			out = append(out, ref)
		}
	}
	for _, editable := range editables {
		var value any
		if err := json.Unmarshal(editable.Data, &value); err != nil {
			continue
		}
		visitStrings(value, func(text string) {
			add(editable.Name, text)
			for _, m := range htmlRefPattern.FindAllStringSubmatch(text, -1) {
				add(editable.Name, m[1])
			}
		})
	}
	return out
}

// visitStrings calls fn for every string value in a decoded JSON tree.
func visitStrings(value any, fn func(string)) {
	switch typed := value.(type) {
	case string:
		fn(typed)
	case []any:
		for _, child := range typed {
			visitStrings(child, fn)
		}
	case map[string]any:
		for _, child := range typed {
			visitStrings(child, fn)
		}
	}
}
