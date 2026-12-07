// Package htmlsan sanitizes untrusted rich-text HTML (WYSIWYG editables,
// brick fields and object wysiwyg fields) with an allowlist: the tags
// and attributes a rich-text editor produces survive, everything that
// could carry scripts, styles or event handlers is removed.
package htmlsan

import (
	"bytes"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// allowedTags maps a tag name to the attributes that survive.
var allowedTags = map[string]map[string]bool{
	"p": {}, "br": {}, "hr": {}, "div": {}, "span": {},
	"b": {}, "strong": {}, "i": {}, "em": {}, "u": {}, "s": {},
	"small": {}, "sub": {}, "sup": {},
	"h1": {}, "h2": {}, "h3": {}, "h4": {}, "h5": {}, "h6": {},
	"ul": {}, "ol": {}, "li": {}, "blockquote": {}, "pre": {}, "code": {},
	"table": {}, "thead": {}, "tbody": {}, "tfoot": {}, "tr": {},
	"td": {"colspan": true, "rowspan": true}, "th": {"colspan": true, "rowspan": true},
	"caption": {},
	"figure":  {"class": true}, "figcaption": {},
	"a":   {"href": true, "title": true},
	"img": {"src": true, "alt": true, "title": true, "width": true, "height": true},
}

// allowedSchemes restricts URLs (href and src) to safe values; relative
// URLs and fragments are fine, javascript:/data:/vbscript: never.
func allowedURL(raw string) bool {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "/") {
		return true
	}
	for _, scheme := range []string{"http://", "https://", "mailto:"} {
		if strings.HasPrefix(trimmed, scheme) {
			return true
		}
	}
	return false
}

// allowedClasses whitelists the class attribute values that survive
// (the studio uses tone classes for alignment on figures).
func allowedClass(value string) string {
	var kept []string
	for _, candidate := range strings.Fields(value) {
		switch candidate {
		case "text-left", "text-center", "text-right", "tonkago-figure":
			kept = append(kept, candidate)
		}
	}
	return strings.Join(kept, " ")
}

// Sanitize parses raw HTML and returns the allowlisted rendering. The
// output never contains script/style/event-handler content.
func Sanitize(raw string) string {
	fragment, err := html.ParseFragment(strings.NewReader(raw), &html.Node{
		Type: html.ElementNode, Data: "div", DataAtom: atom.Div,
	})
	if err != nil {
		return ""
	}
	var out bytes.Buffer
	for _, node := range fragment {
		renderAllowed(&out, node)
	}
	return out.String()
}

// renderAllowed writes one allowed node (and its allowed children)
// recursively; disallowed subtrees disappear, their text stays.
func renderAllowed(out *bytes.Buffer, node *html.Node) {
	switch node.Type {
	case html.TextNode:
		out.WriteString(html.EscapeString(node.Data))
		return
	case html.ElementNode:
		tag := strings.ToLower(node.Data)
		// Content-bearing dangerous elements disappear with everything
		// inside them (script text must never surface).
		if tag == "script" || tag == "style" || tag == "iframe" || tag == "object" || tag == "embed" || tag == "noscript" {
			return
		}
		attrs, ok := allowedTags[tag]
		if !ok {
			// Other disallowed elements: text children still flow through.
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				renderAllowed(out, child)
			}
			return
		}
		out.WriteString("<" + tag)
		for _, attr := range node.Attr {
			name := strings.ToLower(attr.Key)
			value := attr.Val
			switch name {
			case "href", "src":
				if !attrs[name] || !allowedURL(value) {
					continue
				}
			case "class":
				if !attrs[name] {
					continue
				}
				value = allowedClass(value)
				if value == "" {
					continue
				}
			default:
				if !attrs[name] {
					continue
				}
			}
			out.WriteString(" " + name + `="` + html.EscapeString(value) + `"`)
		}
		if isVoid(tag) {
			out.WriteString(">")
			return
		}
		out.WriteString(">")
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			renderAllowed(out, child)
		}
		out.WriteString("</" + tag + ">")
		return
	default:
		// Comments, doctype, ... are dropped entirely.
	}
}

// isVoid reports the void elements that cannot carry children.
func isVoid(tag string) bool {
	switch tag {
	case "br", "hr", "img":
		return true
	default:
		return false
	}
}
