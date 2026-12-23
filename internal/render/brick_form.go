package render

import (
	"html/template"
	"net/url"

	"github.com/TonkaGo/TonkaGoCore/internal/formview"
)

// BrickFormState is the page's form state as brick templates see it:
// the CSRF token of the page and, after a failed or successful brick
// submission, the values/errors or the message of that one brick.
type BrickFormState struct {
	Token      string
	Preview    bool
	Brick      string
	Values     url.Values
	Errors     map[string]string
	Flash      string
	FlashBrick string
	// View renders the definitions of brick actions (BrickContext.Form).
	View *formview.View
}

// SetBrickForm hands the form state to the bricks of the page.
func (v *DocumentView) SetBrickForm(state BrickFormState) { v.brickForm = &state }

// BrickForm is .Form inside a brick template. Values, Errors and Flash
// are only filled for the brick that was submitted, so two forms of
// the same brick type on one page do not share messages.
//
//	<form method="post">
//	  {{ .Form.Hidden }}
//	  <input name="email" value="{{ .Form.Value "email" }}"> {{ .Form.Error "email" }}
//	</form>
//	{{ with .Form.Flash }}<p>{{ . }}</p>{{ end }}
//
// With a definition from BrickContext.Form the brick prints
// {{ .Form.Render }} or the parts of a page form (Start, Field, Parts,
// Submit, End). Without one these print nothing.
type BrickForm struct {
	*formview.Bound
	Token   string
	BrickID string
	Values  url.Values
	Errors  map[string]string
	Flash   string
	Preview bool
}

// Hidden prints the hidden fields every brick form needs: the CSRF
// token of the page and the id of the brick (_brick).
func (f BrickForm) Hidden() template.HTML {
	return template.HTML(`<input type="hidden" name="_csrf" value="` + template.HTMLEscapeString(f.Token) +
		`"><input type="hidden" name="_brick" value="` + template.HTMLEscapeString(f.BrickID) + `">`)
}

// Value returns the submitted value of a field after a failed submit.
func (f BrickForm) Value(name string) string { return f.Values.Get(name) }

// Error returns the error message of a field ("" when none).
func (f BrickForm) Error(name string) string { return f.Errors[name] }

// Failed reports whether this brick's submission had errors.
func (f BrickForm) Failed() bool { return len(f.Errors) > 0 }

func (v *DocumentView) brickFormFor(id string) BrickForm {
	form := BrickForm{BrickID: id, Values: url.Values{}, Errors: map[string]string{}, Preview: v.editmode}
	state := v.brickForm
	if state == nil {
		return form
	}
	form.Token = state.Token
	form.Preview = form.Preview || state.Preview
	if id != "" && state.Brick == id {
		if state.Values != nil {
			form.Values = state.Values
		}
		if state.Errors != nil {
			form.Errors = state.Errors
		}
	}
	if id != "" && state.FlashBrick == id {
		form.Flash = state.Flash
	}
	return form
}
