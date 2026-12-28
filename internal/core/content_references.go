package core

import (
	"encoding/json"
	"html"
	"regexp"
	"strconv"
	"strings"
)

// Internal references are stored in canonical form ("document:<id>",
// "asset:<id>") and resolved to URLs when the content is saved (rich
// text hrefs) or rendered (link values). Moving a document changes its
// URL, not its id, so the references stay valid.
const (
	RefDocument = "document"
	RefAsset    = "asset"
)

// ContentReference is one internal link found in a document editable:
// the editable it sits in and the document or asset it points at.
type ContentReference struct {
	FieldName  string
	TargetType string
	TargetID   int64
}

// refPattern matches a whole value in canonical form, or a legacy path
// that the one-time migration rewrites ("/document/12",
// "/_tonkago/document/12", "/asset/7").
var refPattern = regexp.MustCompile(`^(?:(document|asset):|/(?:_tonkago/)?(document|asset)/)(\d+)$`)

// htmlRefPattern finds internal references in rich-text markup: the
// data-ref attribute and href values.
var htmlRefPattern = regexp.MustCompile(`(?:data-ref|href)="((?:document|asset):\d+|/(?:_tonkago/)?(?:document|asset)/\d+)"`)

var (
	anchorTagPattern = regexp.MustCompile(`(?i)<a\s[^>]*>`)
	refAttrPattern   = regexp.MustCompile(`\s(?:data-ref|href)="[^"]*"`)
	dataRefPattern   = regexp.MustCompile(`\sdata-ref="[^"]*"`)
)

// ParseReference reads a whole value as an internal reference.
func ParseReference(text string) (kind string, id int64, ok bool) {
	match := refPattern.FindStringSubmatch(strings.TrimSpace(text))
	if match == nil {
		return "", 0, false
	}
	kind = match[1]
	if kind == "" {
		kind = match[2]
	}
	id, err := strconv.ParseInt(match[3], 10, 64)
	if err != nil || id <= 0 {
		return "", 0, false
	}
	return kind, id, true
}

// CanonicalReference formats a reference in its stored form.
func CanonicalReference(kind string, id int64) string {
	return kind + ":" + strconv.FormatInt(id, 10)
}

// ContentReferenceSource is a document (and the scope, live or draft)
// whose stored content links to a target.
type ContentReferenceSource struct {
	DocumentID int64
	Scope      string
}

// ReferenceResolver returns the current URL of a reference; ok=false
// when the target cannot be linked (unknown, unpublished, deleted).
type ReferenceResolver func(kind string, id int64) (url string, ok bool)

// ExtractContentReferences returns the distinct internal references of
// the editables, in a stable order.
func ExtractContentReferences(editables []DocumentEditable) []ContentReference {
	seen := make(map[ContentReference]struct{})
	var out []ContentReference
	add := func(field, text string) {
		kind, id, ok := ParseReference(text)
		if !ok {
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
		// Image, gallery and video editables carry asset ids as data keys,
		// galleries also the id of a folder.
		for _, id := range editableAssetIDs([]DocumentEditable{editable}, true) {
			ref := ContentReference{FieldName: editable.Name, TargetType: RefAsset, TargetID: id}
			if _, dup := seen[ref]; !dup {
				seen[ref] = struct{}{}
				out = append(out, ref)
			}
		}
	}
	return out
}

// NormalizeEditables prepares editables for storage: whole-value links
// are stored canonical, and rich-text anchors get a canonical data-ref
// with an href resolved from it. A nil resolver only canonicalizes.
// changed reports whether any editable value was rewritten.
func NormalizeEditables(editables []DocumentEditable, resolve ReferenceResolver) (out []DocumentEditable, changed bool, err error) {
	return rewriteEditables(editables, func(text string) string {
		if kind, id, ok := ParseReference(text); ok {
			return CanonicalReference(kind, id)
		}
		if strings.Contains(text, "<a") {
			return rewriteAnchors(text, resolve)
		}
		return text
	})
}

// ResolveLinkValues returns the editables with their references resolved
// to URLs for this request: whole-value link references become the
// target's URL (empty when it cannot be linked), and rich-text anchors
// with a data-ref get their href re-resolved. Used when rendering pages
// and mails, so stored hrefs can be site-relative while the output
// carries the domain the reader needs.
func ResolveLinkValues(editables []DocumentEditable, resolve ReferenceResolver) ([]DocumentEditable, error) {
	out, _, err := rewriteEditables(editables, func(text string) string {
		if kind, id, ok := ParseReference(text); ok {
			if url, found := resolve(kind, id); found {
				return url
			}
			return ""
		}
		if strings.Contains(text, "<a") {
			return rewriteAnchors(text, resolve)
		}
		return text
	})
	return out, err
}

// rewriteAnchors sets data-ref and href on every anchor that carries an
// internal reference; a stale or invalid data-ref is dropped.
func rewriteAnchors(markup string, resolve ReferenceResolver) string {
	return anchorTagPattern.ReplaceAllStringFunc(markup, func(tag string) string {
		var kind string
		var id int64
		var found bool
		for _, m := range htmlRefPattern.FindAllStringSubmatch(tag, -1) {
			if kind, id, found = ParseReference(m[1]); found {
				break
			}
		}
		if !found {
			return dataRefPattern.ReplaceAllString(tag, "")
		}
		url := ""
		if resolve != nil {
			if resolved, ok := resolve(kind, id); ok {
				url = resolved
			}
		}
		base := refAttrPattern.ReplaceAllString(tag, "")
		attrs := ` data-ref="` + CanonicalReference(kind, id) + `" href="` + html.EscapeString(url) + `"`
		return strings.TrimSuffix(base, ">") + attrs + ">"
	})
}

// rewriteEditables applies fn to every string value of the editables.
// Only editables whose JSON changes are reported as changed.
func rewriteEditables(editables []DocumentEditable, fn func(string) string) ([]DocumentEditable, bool, error) {
	out := make([]DocumentEditable, len(editables))
	anyChanged := false
	for index, editable := range editables {
		out[index] = editable
		decoder := json.NewDecoder(strings.NewReader(string(editable.Data)))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			continue
		}
		next := mapStrings(value, fn)
		var buffer strings.Builder
		encoder := json.NewEncoder(&buffer)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(next); err != nil {
			return nil, false, err
		}
		encoded := []byte(strings.TrimSuffix(buffer.String(), "\n"))
		if string(encoded) != string(editable.Data) {
			out[index].Data = encoded
			anyChanged = true
		}
	}
	return out, anyChanged, nil
}

// mapStrings returns the decoded JSON tree with fn applied to every string.
func mapStrings(value any, fn func(string) string) any {
	switch typed := value.(type) {
	case string:
		// Brick payloads can be JSON stored inside a string (doubly
		// encoded); the references inside it are rewritten too.
		if trimmed := strings.TrimSpace(typed); strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
			decoder := json.NewDecoder(strings.NewReader(trimmed))
			decoder.UseNumber()
			var inner any
			if decoder.Decode(&inner) == nil && !decoder.More() {
				var buffer strings.Builder
				encoder := json.NewEncoder(&buffer)
				encoder.SetEscapeHTML(false)
				if encoder.Encode(mapStrings(inner, fn)) == nil {
					return strings.TrimSuffix(buffer.String(), "\n")
				}
			}
		}
		return fn(typed)
	case []any:
		for index, child := range typed {
			typed[index] = mapStrings(child, fn)
		}
		return typed
	case map[string]any:
		for key, child := range typed {
			typed[key] = mapStrings(child, fn)
		}
		return typed
	default:
		return value
	}
}

// EditableAssetIDs returns the assets the editables use: image and video
// editables (asset_id), galleries (asset_ids) and canonical asset
// references. Used to render their thumbnails ahead of time.
func EditableAssetIDs(editables []DocumentEditable) []int64 {
	return editableAssetIDs(editables, false)
}

func editableAssetIDs(editables []DocumentEditable, folders bool) []int64 {
	seen := make(map[int64]struct{})
	var out []int64
	add := func(value any) {
		var id int64
		switch typed := value.(type) {
		case json.Number:
			id, _ = typed.Int64()
		case float64:
			id = int64(typed)
		case string:
			if kind, parsed, ok := ParseReference(typed); ok && kind == RefAsset {
				id = parsed
			} else {
				id, _ = strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
			}
		}
		if id > 0 {
			if _, dup := seen[id]; !dup {
				seen[id] = struct{}{}
				out = append(out, id)
			}
		}
	}
	var visit func(any)
	visit = func(value any) {
		switch typed := value.(type) {
		case map[string]any:
			for key, child := range typed {
				switch key {
				case "asset_id":
					add(child)
				case "folder_id":
					if folders {
						add(child)
					}
				case "asset_ids":
					if list, ok := child.([]any); ok {
						for _, item := range list {
							add(item)
						}
					} else {
						add(child)
					}
				}
				visit(child)
			}
		case []any:
			for _, child := range typed {
				visit(child)
			}
		case string:
			if inner, ok := jsonInString(typed); ok {
				visit(inner)
				return
			}
			if kind, _, ok := ParseReference(typed); ok && kind == RefAsset {
				add(typed)
			}
		}
	}
	for _, editable := range editables {
		decoder := json.NewDecoder(strings.NewReader(string(editable.Data)))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			continue
		}
		visit(value)
	}
	return out
}

// jsonInString decodes a string that holds a JSON object or array (brick
// payloads are stored doubly encoded). ok is false for ordinary text.
func jsonInString(text string) (any, bool) {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "{") && !strings.HasPrefix(trimmed, "[") {
		return nil, false
	}
	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.UseNumber()
	var inner any
	if err := decoder.Decode(&inner); err != nil || decoder.More() {
		return nil, false
	}
	return inner, true
}

// visitStrings calls fn for every string value in a decoded JSON tree,
// including the strings inside doubly encoded JSON.
func visitStrings(value any, fn func(string)) {
	switch typed := value.(type) {
	case string:
		if inner, ok := jsonInString(typed); ok {
			visitStrings(inner, fn)
			return
		}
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
