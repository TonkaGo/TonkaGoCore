package site

import (
	"context"
	"log/slog"

	"github.com/TonkaGo/TonkaGoCore/i18n"
)

// T is the short form of Translate for a single text: an optional domain
// followed by an optional Vars dictionary of named placeholders. A missing
// text returns the key. An error is logged and returns the key as well; use
// Translate to handle it.
//
//	c.T("films.label", "shop")
//	c.T("Hello {name}", site.Vars{"name": name})
func (c *Context) T(key string, args ...any) string {
	return translated(c.Context, c.Translate, key, args)
}

// T is the short form of Translate, see Context.T.
func (c *BrickContext) T(key string, args ...any) string {
	return translated(c.Context, c.Translate, key, args)
}

// T returns a text for a form message like Context.T. Form requests read
// texts only, they never register a missing one.
func (c *FormContext) T(key string, args ...any) string {
	domain := ""
	if len(args) > 0 {
		if name, ok := args[0].(string); ok {
			domain, args = name, args[1:]
		}
	}
	text := ""
	switch {
	case domain == "" && c.Translate != nil:
		text = c.Translate(key)
	case domain != "" && c.TranslateIn != nil:
		text = c.TranslateIn(domain, key)
	}
	if text == "" {
		text = key
	}
	if len(args) == 0 {
		return text
	}
	values, ok := args[0].(Vars)
	if !ok || len(args) != 1 {
		slog.WarnContext(logContext(c.Context), "translation expects an optional domain followed by site.Vars", "key", key)
		return key
	}
	return i18n.Format(text, values)
}

func translated(ctx context.Context, translate func(string, ...any) (string, error), key string, args []any) string {
	if translate == nil {
		return key
	}
	text, err := translate(key, args...)
	if err != nil {
		slog.WarnContext(logContext(ctx), "translation failed", "key", key, "error", err)
		return key
	}
	return text
}

func logContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}
