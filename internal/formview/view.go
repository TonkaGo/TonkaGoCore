// Package formview is the .Form value of page templates: the CSRF
// token, redisplay values and errors, the flash message and the form
// definitions a page action registered (site.Context.Form).
//
//	{{ .Form.Render }}                       the only/first form
//	{{ .Form.Start }}{{ .Form.Field "email" }}{{ .Form.Submit }}{{ .Form.End }}
//	{{ (.Form.Get "newsletter").Render }}    one of several forms
package formview

import (
	"html/template"
	"net/url"

	"github.com/TonkaGo/TonkaGoCore/site"
	"github.com/TonkaGo/TonkaGoCore/site/form"
)

// Security derives the per-form protection values.
type Security interface {
	HoneypotName(form string) string
	JSToken(form, token string) string
}

// View is the form state of one page render.
type View struct {
	Token   string
	Values  url.Values
	Errors  map[string]string
	Flash   string
	Preview bool
	// Brick is the id of the brick whose form Values/Errors belong to
	// (brick controllers); BrickFlash/FlashBrick carry the success
	// message of a brick form to that brick only.
	Brick      string
	BrickFlash string
	FlashBrick string

	locale   form.Locale
	security Security
	captcha  *form.CaptchaWidget
	uses     []site.FormUse
	emitted  map[string]bool
	placed   string
}

// NewPreview is the disabled form state of studio previews.
func NewPreview() *View {
	return &View{Preview: true, Values: url.Values{}, Errors: map[string]string{}}
}

// Configure sets language, protection and captcha (host side).
func (v *View) Configure(locale form.Locale, security Security, captcha *form.CaptchaWidget) {
	v.locale, v.security, v.captcha = locale, security, captcha
}

// Attach registers the forms of the page action (host side).
func (v *View) Attach(uses []site.FormUse) { v.uses = uses }

func (v *View) state(definition *form.Definition, prefill map[string]any) form.RenderState {
	if v.emitted == nil {
		v.emitted = map[string]bool{}
	}
	state := form.RenderState{
		Token: v.Token, Values: v.Values, Errors: v.Errors, Prefill: prefill, Flash: v.Flash,
		Locale: v.locale, Captcha: v.captcha, Preview: v.Preview, Emitted: v.emitted, Brick: v.placed,
	}
	if v.Brick != v.placed {
		// The submission belongs to another form of the page.
		state.Values, state.Errors = nil, nil
	}
	if v.security != nil && !v.Preview {
		state.Honeypot = v.security.HoneypotName(definition.Name())
		state.JSToken = v.security.JSToken(definition.Name(), v.Token)
	}
	return state
}

// ForBrick binds a form to a placed brick. Values, errors and the message
// belong to that brick only; scripts and styles are shared with the page.
func (v *View) ForBrick(id string, use site.FormUse) *Bound {
	if v == nil || use.Definition == nil {
		return nil
	}
	if v.emitted == nil {
		v.emitted = map[string]bool{}
	}
	brick := *v
	brick.placed, brick.Flash = id, ""
	if id != "" && v.FlashBrick == id {
		brick.Flash = v.BrickFlash
	}
	return &Bound{view: &brick, use: use}
}

// Bound is one registered form ready to render.
type Bound struct {
	view *View
	use  site.FormUse
}

// Get returns the named form (nil when the page action did not
// register it; methods on nil render nothing).
func (v *View) Get(name string) *Bound {
	for _, use := range v.uses {
		if use.Definition.Name() == name {
			return &Bound{view: v, use: use}
		}
	}
	return nil
}

func (v *View) first() *Bound {
	if v == nil || len(v.uses) == 0 {
		return nil
	}
	return &Bound{view: v, use: v.uses[0]}
}

// Has reports a registered form.
func (v *View) Has(name string) bool { return v.Get(name) != nil }

// Render, Start, Field, Submit, End and Error work on the first form.
func (v *View) Render() template.HTML                { return v.first().Render() }
func (v *View) Start() template.HTML                 { return v.first().Start() }
func (v *View) Field(name string) template.HTML      { return v.first().Field(name) }
func (v *View) Submit() template.HTML                { return v.first().Submit() }
func (v *View) Parts(name string) *form.FieldParts   { return v.first().Parts(name) }
func (v *View) Label(name string) template.HTML      { return v.first().Label(name) }
func (v *View) Widget(name string) template.HTML     { return v.first().Widget(name) }
func (v *View) Help(name string) template.HTML       { return v.first().Help(name) }
func (v *View) FieldError(name string) template.HTML { return v.first().FieldError(name) }
func (v *View) End() template.HTML                   { return v.first().End() }
func (v *View) Error(name string) string             { return v.Errors[name] }
func (v *View) HasErrors() bool                      { return len(v.Errors) > 0 }
func (v *View) Value(name string) string             { return v.Values.Get(name) }
func (b *Bound) state() form.RenderState             { return b.view.state(b.use.Definition, b.use.Prefill) }
func (b *Bound) Render() template.HTML {
	if b == nil {
		return ""
	}
	return b.use.Definition.Render(b.state())
}

// Start opens the form (stylesheet, form tag, security fields, flash,
// error summary).
func (b *Bound) Start() template.HTML {
	if b == nil {
		return ""
	}
	return b.use.Definition.RenderStart(b.state())
}

// Field renders one field with label, help and error.
func (b *Bound) Field(name string) template.HTML {
	if b == nil {
		return ""
	}
	return b.use.Definition.RenderField(name, b.state())
}

// Parts returns one field split into Label, Widget, Help and Error (plus
// ID, Class, Required, Invalid, Value) for a custom layout; nil for an
// unknown field.
func (b *Bound) Parts(name string) *form.FieldParts {
	if b == nil {
		return nil
	}
	return b.use.Definition.RenderParts(name, b.state())
}

// Label, Widget, Help and FieldError render single building blocks of a
// field, e.g. {{ .Form.Label "email" }}{{ .Form.Widget "email" }}.
func (b *Bound) Label(name string) template.HTML {
	return b.part(name, func(p *form.FieldParts) template.HTML { return p.Label })
}
func (b *Bound) Widget(name string) template.HTML {
	return b.part(name, func(p *form.FieldParts) template.HTML { return p.Widget })
}
func (b *Bound) Help(name string) template.HTML {
	return b.part(name, func(p *form.FieldParts) template.HTML { return p.Help })
}
func (b *Bound) FieldError(name string) template.HTML {
	return b.part(name, func(p *form.FieldParts) template.HTML { return p.Error })
}

func (b *Bound) part(name string, pick func(*form.FieldParts) template.HTML) template.HTML {
	if parts := b.Parts(name); parts != nil {
		return pick(parts)
	}
	return ""
}

// Submit renders the submit button.
func (b *Bound) Submit() template.HTML {
	if b == nil {
		return ""
	}
	return b.use.Definition.RenderSubmit(b.state())
}

// End adds honeypot and captcha, closes the form and adds the script.
func (b *Bound) End() template.HTML {
	if b == nil {
		return ""
	}
	return b.use.Definition.RenderEnd(b.state())
}
