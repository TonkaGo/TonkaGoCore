package render

import (
	"errors"
	"fmt"
	"html"
	"io"
	"strconv"
	"strings"

	xhtml "golang.org/x/net/html"
)

// inkyTags are the Foundation Inky elements converted to email-safe
// table markup (a deliberate subset: grid, spacer, button, callout,
// center and menu — responsive behavior comes from the template's
// own <style> block, like with hand-written table emails).
var inkyTags = []string{
	"container", "wrapper", "row", "columns", "column",
	"spacer", "button", "callout", "center", "menu", "item",
}

var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

// HasInkyTags reports whether html uses Inky markup.
func HasInkyTags(s string) bool {
	for _, tag := range inkyTags {
		if strings.Contains(s, "<"+tag) {
			return true
		}
	}
	return false
}

// MaybeConvertInky converts Inky markup when present and returns
// the input unchanged otherwise.
func MaybeConvertInky(s string) string {
	if !HasInkyTags(s) {
		return s
	}
	return ConvertInky(s)
}

// ConvertInky rewrites Inky elements to table-based email HTML.
// Unknown tags, text, comments and doctypes pass through unchanged.
func ConvertInky(input string) string {
	tokenizer := xhtml.NewTokenizer(strings.NewReader(input))
	var out strings.Builder
	var closers []string
	skipSpacer := 0
	for {
		tt := tokenizer.Next()
		if tt == xhtml.ErrorToken {
			if err := tokenizer.Err(); err != nil && !errors.Is(err, io.EOF) {
				// Best effort: return what was converted so far.
				_ = err
			}
			break
		}
		nameBytes, _ := tokenizer.TagName()
		tag := string(nameBytes)
		if skipSpacer > 0 {
			if tt == xhtml.StartTagToken && tag == "spacer" {
				skipSpacer++
			}
			if tt == xhtml.EndTagToken && tag == "spacer" {
				skipSpacer--
			}
			continue
		}
		switch tt {
		case xhtml.TextToken, xhtml.CommentToken, xhtml.DoctypeToken:
			out.Write(tokenizer.Raw())
		case xhtml.StartTagToken:
			attrs := inkyAttrs(tokenizer)
			if tag == "spacer" {
				out.WriteString(spacerHTML(attrs))
				skipSpacer = 1
				continue
			}
			open, close, converted := inkyOpen(tag, attrs)
			out.WriteString(open)
			if converted {
				closers = append(closers, close)
			}
		case xhtml.SelfClosingTagToken:
			attrs := inkyAttrs(tokenizer)
			if tag == "spacer" {
				out.WriteString(spacerHTML(attrs))
			} else if converted, ok := inkySelfClosing(tag, attrs); ok {
				out.WriteString(converted)
			} else {
				out.WriteString(passthroughTag(tag, attrs, true))
			}
		case xhtml.EndTagToken:
			if isInkyTag(tag) {
				if len(closers) > 0 {
					out.WriteString(closers[len(closers)-1])
					closers = closers[:len(closers)-1]
				} else {
					out.WriteString(inkyClose(tag))
				}
			} else {
				out.WriteString("</" + tag + ">")
			}
		}
	}
	return out.String()
}

func isInkyTag(tag string) bool {
	for _, t := range inkyTags {
		if tag == t {
			return true
		}
	}
	return false
}

func inkyAttrs(tokenizer *xhtml.Tokenizer) []xhtml.Attribute {
	var attrs []xhtml.Attribute
	for {
		key, val, more := tokenizer.TagAttr()
		attrs = append(attrs, xhtml.Attribute{Key: string(key), Val: string(val)})
		if !more {
			break
		}
	}
	return attrs
}

func attrValue(attrs []xhtml.Attribute, key string) string {
	for _, attr := range attrs {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func classAttr(attrs []xhtml.Attribute) string {
	if c := attrValue(attrs, "class"); c != "" {
		return ` class="` + html.EscapeString(c) + `"`
	}
	return ""
}

func passthroughTag(tag string, attrs []xhtml.Attribute, selfClosing bool) string {
	var b strings.Builder
	b.WriteString("<" + tag)
	for _, attr := range attrs {
		b.WriteString(" " + attr.Key + `="` + html.EscapeString(attr.Val) + `"`)
	}
	if selfClosing && !voidElements[tag] {
		b.WriteString("></" + tag + ">")
		return b.String()
	}
	b.WriteString(">")
	return b.String()
}

func spacerHTML(attrs []xhtml.Attribute) string {
	size := attrValue(attrs, "size")
	if size == "" {
		size = attrValue(attrs, "height")
	}
	if size == "" {
		size = "16"
	}
	escaped := html.EscapeString(size)
	return fmt.Sprintf(`<table role="presentation" width="100%%" cellpadding="0" cellspacing="0"><tr><td height="%s" style="font-size:1px;line-height:%spx;">&nbsp;</td></tr></table>`, escaped, escaped)
}

func columnsWidth(attrs []xhtml.Attribute) string {
	large := attrValue(attrs, "large")
	if large == "" {
		large = attrValue(attrs, "small")
	}
	n, err := strconv.Atoi(large)
	if err != nil || n <= 0 || n >= 12 {
		return ""
	}
	return strconv.FormatFloat(float64(n)*100/12, 'f', -1, 64)
}

func buttonOpen(attrs []xhtml.Attribute) string {
	href := attrValue(attrs, "href")
	if href == "" {
		href = "#"
	}
	target := ""
	if t := attrValue(attrs, "target"); t != "" {
		target = ` target="` + html.EscapeString(t) + `"`
	}
	return fmt.Sprintf(`<table role="presentation" cellpadding="0" cellspacing="0"><tr><td bgcolor="#2199e8" style="border-radius:4px;"><a href="%s" style="display:inline-block;padding:10px 20px;color:#ffffff;text-decoration:none;font-weight:bold;"%s>`, html.EscapeString(href), target)
}

func inkyOpen(tag string, attrs []xhtml.Attribute) (open string, close string, converted bool) {
	switch tag {
	case "container", "wrapper":
		return `<table role="presentation" width="100%" cellpadding="0" cellspacing="0"` + classAttr(attrs) + `><tr><td align="center"><table role="presentation" width="600" cellpadding="0" cellspacing="0" style="width:100%;max-width:600px;margin:0 auto;">`,
			`</table></td></tr></table>`, true
	case "row", "menu":
		return `<table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr>`, `</tr></table>`, true
	case "columns", "column":
		if pct := columnsWidth(attrs); pct != "" {
			return `<td width="` + pct + `%" style="width:` + pct + `%;"` + classAttr(attrs) + `>`, `</td>`, true
		}
		return `<td` + classAttr(attrs) + `>`, `</td>`, true
	case "button":
		return buttonOpen(attrs), `</a></td></tr></table>`, true
	case "callout":
		return `<div` + classAttr(attrs) + ` style="background:#f3f3f3;padding:12px;">`, `</div>`, true
	case "center":
		return `<div style="text-align:center;">`, `</div>`, true
	case "item":
		if href := attrValue(attrs, "href"); href != "" {
			return `<td style="padding:0 8px;"><a href="` + html.EscapeString(href) + `">`, `</a></td>`, true
		}
		return `<td style="padding:0 8px;">`, `</td>`, true
	default:
		return passthroughTag(tag, attrs, false), "", false
	}
}

func inkyClose(tag string) string {
	switch tag {
	case "container", "wrapper":
		return `</table></td></tr></table>`
	case "row", "menu":
		return `</tr></table>`
	case "columns", "column", "item":
		return `</td>`
	case "button":
		return `</a></td></tr></table>`
	case "callout", "center":
		return `</div>`
	default:
		return "</" + tag + ">"
	}
}

func inkySelfClosing(tag string, attrs []xhtml.Attribute) (string, bool) {
	open, close, converted := inkyOpen(tag, attrs)
	if !converted {
		return "", false
	}
	return open + close, true
}
