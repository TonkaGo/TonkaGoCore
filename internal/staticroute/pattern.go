// Package staticroute compiles route patterns such as /news/{id} or
// /archiv/{year:[0-9]{4}}/{slug}: one pattern both matches an incoming
// path (placeholder values out) and builds a path (values in).
package staticroute

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

const defaultPlaceholder = `[^/]+`

var nameOK = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

type part struct {
	literal string
	name    string
	rx      *regexp.Regexp // anchored, for building
}

// Pattern is a compiled route pattern.
type Pattern struct {
	source string
	parts  []part
	match  *regexp.Regexp
	names  []string
	// groups names the capture groups of a regular-expression pattern
	// in order (nil for {name} patterns, which use named groups).
	groups []string
}

// Compile parses a pattern: literal text and {name} or {name:regex}
// placeholders. Placeholders match one path segment unless a regex says
// otherwise; every name may appear once.
func Compile(pattern string) (*Pattern, error) {
	if !strings.HasPrefix(pattern, "/") || strings.ContainsAny(pattern, "?#\\\r\n ") {
		return nil, fmt.Errorf("der Pfad muss mit / beginnen und darf keine Leerzeichen, ? oder # enthalten")
	}
	p := &Pattern{source: pattern}
	var expr strings.Builder
	expr.WriteString("^")
	seen := map[string]bool{}
	rest := pattern
	for rest != "" {
		open := strings.IndexByte(rest, '{')
		if open < 0 {
			p.parts = append(p.parts, part{literal: rest})
			expr.WriteString(regexp.QuoteMeta(rest))
			break
		}
		if open > 0 {
			p.parts = append(p.parts, part{literal: rest[:open]})
			expr.WriteString(regexp.QuoteMeta(rest[:open]))
		}
		depth, end := 0, -1
		for i := open; i < len(rest); i++ {
			switch rest[i] {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					end = i
				}
			}
			if end >= 0 {
				break
			}
		}
		if end < 0 {
			return nil, fmt.Errorf("der Platzhalter ohne schließende Klammer")
		}
		inner := rest[open+1 : end]
		name, rx := inner, defaultPlaceholder
		if colon := strings.IndexByte(inner, ':'); colon >= 0 {
			name, rx = inner[:colon], inner[colon+1:]
		}
		if !nameOK.MatchString(name) {
			return nil, fmt.Errorf("ungültiger Platzhalter-Name %q", name)
		}
		if seen[name] {
			return nil, fmt.Errorf("der Platzhalter %q kommt mehrfach vor", name)
		}
		seen[name] = true
		compiled, err := regexp.Compile("^(?:" + rx + ")$")
		if err != nil {
			return nil, fmt.Errorf("ungültiger Ausdruck für %q: %v", name, err)
		}
		p.parts = append(p.parts, part{name: name, rx: compiled})
		p.names = append(p.names, name)
		expr.WriteString("(?P<" + name + ">" + rx + ")")
		rest = rest[end+1:]
	}
	expr.WriteString("/?$")
	match, err := regexp.Compile(expr.String())
	if err != nil {
		return nil, fmt.Errorf("ungültiges Muster: %v", err)
	}
	p.match = match
	return p, nil
}

var reverseToken = regexp.MustCompile(`%([a-zA-Z_][a-zA-Z0-9_]*)|\{([a-zA-Z_][a-zA-Z0-9_]*)\}`)

// New compiles a route. Without variables the pattern uses {name}
// placeholders (Compile). With variables — comma separated names —
// the pattern is a regular expression like in Pimcore
// (/shop/([a-z-]+)/(\d+)): its capture groups are named by the
// variables in order, and reverse is the template for links
// (/shop/%category/%id or /shop/{category}/{id}).
func New(pattern, variables, reverse string) (*Pattern, error) {
	if strings.TrimSpace(variables) == "" {
		return Compile(pattern)
	}
	names := []string{}
	seen := map[string]bool{}
	for _, name := range strings.Split(variables, ",") {
		name = strings.TrimSpace(name)
		if !nameOK.MatchString(name) {
			return nil, fmt.Errorf("ungültiger Variablen-Name %q", name)
		}
		if seen[name] {
			return nil, fmt.Errorf("die Variable %q kommt mehrfach vor", name)
		}
		seen[name] = true
		names = append(names, name)
	}
	if strings.ContainsAny(pattern, "\r\n") || pattern == "" {
		return nil, fmt.Errorf("ungültiger Ausdruck")
	}
	source := pattern
	if !strings.HasPrefix(source, "^") {
		source = "^" + source
	}
	if !strings.HasSuffix(source, "$") {
		source += "/?$"
	}
	match, err := regexp.Compile(source)
	if err != nil {
		return nil, fmt.Errorf("ungültiger Ausdruck: %v", err)
	}
	if match.NumSubexp() != len(names) {
		return nil, fmt.Errorf("der Ausdruck hat %d Gruppen, es sind %d Variablen angegeben", match.NumSubexp(), len(names))
	}
	p := &Pattern{source: pattern, match: match, names: names, groups: names}
	// The reverse template becomes literal and placeholder parts.
	rest := strings.TrimSpace(reverse)
	for rest != "" {
		loc := reverseToken.FindStringSubmatchIndex(rest)
		if loc == nil {
			p.parts = append(p.parts, part{literal: rest})
			break
		}
		if loc[0] > 0 {
			p.parts = append(p.parts, part{literal: rest[:loc[0]]})
		}
		var name string
		if loc[2] >= 0 {
			name = rest[loc[2]:loc[3]]
		} else {
			name = rest[loc[4]:loc[5]]
		}
		if !seen[name] {
			return nil, fmt.Errorf("das Reverse nutzt die unbekannte Variable %q", name)
		}
		p.parts = append(p.parts, part{name: name, rx: regexp.MustCompile(`^.+$`)})
		rest = rest[loc[1]:]
	}
	if len(p.parts) > 0 && !strings.HasPrefix(strings.TrimSpace(reverse), "/") {
		return nil, fmt.Errorf("das Reverse muss mit / beginnen")
	}
	return p, nil
}

// Names lists the placeholders in order.
func (p *Pattern) Names() []string { return p.names }

// Match returns the placeholder values when the path fits; values are
// URL-decoded already (the router matches the decoded path).
func (p *Pattern) Match(path string) (map[string]string, bool) {
	found := p.match.FindStringSubmatch(path)
	if found == nil {
		return nil, false
	}
	values := map[string]string{}
	if p.groups != nil {
		for i, name := range p.groups {
			values[name] = found[i+1]
		}
		return values, true
	}
	for i, name := range p.match.SubexpNames() {
		if name != "" {
			values[name] = found[i]
		}
	}
	return values, true
}

// Build fills the placeholders; a missing or non-matching value is an
// error so a wrong link never goes unnoticed.
func (p *Pattern) Build(values map[string]string) (string, error) {
	if len(p.parts) == 0 {
		return "", fmt.Errorf("kein Reverse-Muster definiert")
	}
	var b strings.Builder
	for _, item := range p.parts {
		if item.name == "" {
			b.WriteString(item.literal)
			continue
		}
		value, ok := values[item.name]
		if !ok || value == "" {
			return "", fmt.Errorf("der Parameter %q fehlt", item.name)
		}
		if !item.rx.MatchString(value) {
			return "", fmt.Errorf("der Parameter %q: %q passt nicht zum Muster", item.name, value)
		}
		b.WriteString(url.PathEscape(value))
	}
	return b.String(), nil
}
