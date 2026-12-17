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
	"p": {"class": true, "style": true}, "br": {}, "hr": {},
	"div": {"class": true, "style": true}, "span": {},
	"b": {}, "strong": {}, "i": {}, "em": {}, "u": {}, "s": {},
	"small": {}, "sub": {}, "sup": {},
	"h1": {"class": true, "style": true}, "h2": {"class": true, "style": true},
	"h3": {"class": true, "style": true}, "h4": {"class": true, "style": true},
	"h5": {"class": true, "style": true}, "h6": {"class": true, "style": true},
	"ul": {}, "ol": {}, "li": {"class": true, "style": true},
	"blockquote": {"class": true, "style": true}, "pre": {"class": true, "style": true}, "code": {},
	"table": {}, "thead": {}, "tbody": {}, "tfoot": {}, "tr": {},
	"td": {"colspan": true, "rowspan": true}, "th": {"colspan": true, "rowspan": true},
	"caption": {},
	"figure":  {"class": true}, "figcaption": {},
	// data-ref carries the canonical internal reference (document:<id>,
	// asset:<id>); the href is rewritten from it on every save.
	"a":   {"href": true, "title": true, "data-ref": true},
	"img": {"src": true, "alt": true, "title": true, "width": true, "height": true},
}

// allowedSchemes restricts URLs (href and src) to safe values; relative
// URLs and fragments are fine, javascript:/data:/vbscript: never.
func allowedURL(raw string) bool {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "/") {
		return true
	}
	for _, scheme := range []string{"http://", "https://", "mailto:", "tel:"} {
		if strings.HasPrefix(trimmed, scheme) {
			return true
		}
	}
	return false
}

// allowedClasses keeps safe presentation classes used by the editor and
// project WYSIWYG styles.
func allowedClass(value string) string {
	var kept []string
	for _, candidate := range strings.Fields(value) {
		switch candidate {
		case "text-left", "text-center", "text-right", "text-justify", "tonkago-figure":
			kept = append(kept, candidate)
		default:
			if isWysiwygClass(candidate) {
				kept = append(kept, candidate)
			}
		}
	}
	return strings.Join(kept, " ")
}

func isWysiwygClass(value string) bool {
	const prefix = "tonkago-rte-"
	if !strings.HasPrefix(value, prefix) || len(value) > 80 || len(value) == len(prefix) {
		return false
	}
	for _, char := range value[len(prefix):] {
		asciiLetter := char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z'
		asciiDigit := char >= '0' && char <= '9'
		if !asciiLetter && !asciiDigit && char != '-' && char != '_' {
			return false
		}
	}
	return true
}

func allowedStyle(value string) string {
	for _, declaration := range strings.Split(value, ";") {
		property, rawValue, found := strings.Cut(declaration, ":")
		if !found || !strings.EqualFold(strings.TrimSpace(property), "text-align") {
			continue
		}
		alignment := strings.ToLower(strings.TrimSpace(rawValue))
		switch alignment {
		case "left", "center", "right", "justify":
			return "text-align: " + alignment
		}
	}
	return ""
}

const (
	// maxInput bounds one rich-text value.
	maxInput = 4 << 20
	// maxReconstruction bounds the work of the HTML5 tree builder,
	// which clones every open formatting element for each later
	// block: a few hundred <b id=n> followed by many <p> would
	// otherwise grow into millions of nodes from a small input.
	maxReconstruction = 2_000_000
)

// formattingTags are the elements the HTML5 parser keeps in its list of
// active formatting elements (and reconstructs).
var formattingTags = map[string]bool{
	"a": true, "b": true, "big": true, "code": true, "em": true, "font": true, "i": true,
	"nobr": true, "s": true, "small": true, "strike": true, "strong": true, "tt": true, "u": true,
}

// expansionTooLarge estimates in one linear pass how many nodes parsing
// would create through formatting reconstruction.
func expansionTooLarge(raw string) bool {
	if len(raw) > maxInput {
		return true
	}
	tokenizer := html.NewTokenizer(strings.NewReader(raw))
	open, cost := 0, 0
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return false
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := tokenizer.TagName()
			if formattingTags[strings.ToLower(string(name))] {
				open++
			}
			cost += open + 1
		case html.EndTagToken:
			name, _ := tokenizer.TagName()
			if formattingTags[strings.ToLower(string(name))] && open > 0 {
				open--
			}
		case html.TextToken:
			cost += open + 1
		}
		if cost > maxReconstruction {
			return true
		}
	}
}

// textOnly returns the escaped text of raw without any markup: the safe
// result for input whose parse would be too expensive.
func textOnly(raw string) string {
	tokenizer := html.NewTokenizer(strings.NewReader(raw))
	var out bytes.Buffer
	skip := ""
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return out.String()
		case html.StartTagToken:
			name, _ := tokenizer.TagName()
			if tag := strings.ToLower(string(name)); skip == "" && droppedWithContent(tag) {
				skip = tag
			}
		case html.EndTagToken:
			name, _ := tokenizer.TagName()
			if strings.ToLower(string(name)) == skip {
				skip = ""
			}
		case html.TextToken:
			if skip == "" {
				out.WriteString(html.EscapeString(string(tokenizer.Text())))
			}
		}
	}
}

// droppedWithContent names the elements that disappear together with
// everything inside them (script text must never surface).
func droppedWithContent(tag string) bool {
	switch tag {
	case "script", "style", "iframe", "object", "embed", "noscript", "template", "textarea", "title", "xmp", "noembed", "noframes":
		return true
	default:
		return false
	}
}

// Sanitize parses raw HTML and returns the allowlisted rendering. The
// output never contains script/style/event-handler content.
func Sanitize(raw string) string {
	if expansionTooLarge(raw) {
		return textOnly(raw)
	}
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
			case "style":
				if !attrs[name] {
					continue
				}
				value = allowedStyle(value)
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
