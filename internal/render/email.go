package render

import (
	"fmt"
	"html/template"
	"regexp"
	"strings"
)

func compiledInky(name string) bool {
	return strings.HasPrefix(name, "site/emails/") && strings.HasSuffix(name, ".inky.html")
}

// RenderEmail is shared by Studio and delivery. Precompiled Inky templates
// already contain final HTML. Running the legacy pass would rewrite e.g. center.
func (e *TemplateEngine) RenderEmail(name string, data any) (string, error) {
	html, err := e.Render(name, data)
	if err != nil || compiledInky(name) {
		return html, err
	}
	return MaybeConvertInky(html), nil
}

var outlookComment = regexp.MustCompile("(?is)<!--(?:\\[if [^\\]]*mso[^\\]]*\\]>.*?|<!\\[endif\\])-->")

// html/template removes HTML comments. Preserve only static conditional
// markup in the trusted template source, never data from editors or recipients.
func prepareEmail(name, source string, funcs template.FuncMap) (string, error) {
	if !compiledInky(name) {
		return source, nil
	}
	var err error
	n := 0
	source = outlookComment.ReplaceAllStringFunc(source, func(comment string) string {
		if strings.Contains(comment, "{{") {
			err = fmt.Errorf("%s: dynamic Outlook comment, use static button text and URLs or compile without --bulletproof-buttons", name)
			return ""
		}
		n++
		key := fmt.Sprintf("inkyOutlook%d", n)
		funcs[key] = func() template.HTML { return template.HTML(comment) }
		return "{{" + key + "}}"
	})
	return source, err
}
