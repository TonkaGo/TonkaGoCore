package form

import (
	"html/template"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

var starsTemplate = template.Must(template.New("stars").Parse(
	`{{range .Stars}}<label><input type="radio" id="{{$.ID}}-{{.}}" value="{{.}}" {{$.Attributes}}{{if eq . $.Value}} checked{{end}}>{{.}}</label>{{end}}`))

var starsType = FieldType{
	Name: "stars", Label: "Stars", Group: true,
	Render: func(in FieldInput) template.HTML {
		var b strings.Builder
		if err := starsTemplate.Execute(&b, struct {
			FieldInput
			Stars []string
		}{in, []string{"1", "2", "3"}}); err != nil {
			return ""
		}
		return template.HTML(b.String())
	},
	Validate: func(value string, _ *Field, _ Locale) (any, string) {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 3 {
			return nil, "Choose 1 to 3 stars."
		}
		return float64(n), ""
	},
}

var codeType = FieldType{
	Name: "code", Choices: true,
	Render: func(in FieldInput) template.HTML {
		return template.HTML(`<input id="` + template.HTMLEscapeString(in.ID) + `" value="` + template.HTMLEscapeString(in.Value) + `" ` + string(in.Attributes) + `>`)
	},
}

func TestCustomFieldRender(t *testing.T) {
	d := New("rating").Custom("score", starsType, Label("<Score>"), Required()).
		Custom("code", codeType, Options(Choices("a", "A")), Label("Code"))
	state := RenderState{Values: url.Values{FieldForm: {"rating"}, "score": {"2"}, "code": {`"><script>`}}, Errors: map[string]string{"code": "No"}}
	got := string(d.RenderField("score", RenderState{Preview: true}))
	for _, want := range []string{`<fieldset class="tonkago-form-field tonkago-form-field--stars is-required"`, `&lt;Score&gt;`, `name="score"`, ` required`, ` disabled`, `data-msg-required=`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, " checked") {
		t.Error("nothing is selected yet")
	}
	if got = string(d.RenderField("score", state)); !strings.Contains(got, `value="2" name="score"`) || strings.Count(got, " checked") != 1 {
		t.Errorf("posted value lost: %s", got)
	}
	got = string(d.RenderField("code", state))
	if strings.Contains(got, "<script>") || !strings.Contains(got, `aria-invalid="true"`) || !strings.Contains(got, `<label for="tf-rating-code">`) {
		t.Errorf("input: %s", got)
	}
}

func TestCustomFieldValidate(t *testing.T) {
	d := New("rating").
		Custom("score", starsType, Required(), Min(2), Check(func(v any) string {
			if v.(float64) == 3 {
				return "Too good."
			}
			return ""
		})).
		Custom("code", codeType, Options(Choices("a", "A")))
	for _, tc := range []struct {
		score, code []string
		field       string
		text        string
	}{
		{score: []string{"2"}, code: []string{"a"}},
		{score: []string{"2"}},
		{score: nil, field: "score"},
		{score: []string{"9"}, field: "score", text: "Choose 1 to 3 stars."},
		{score: []string{"1"}, field: "score"},
		{score: []string{"3"}, field: "score", text: "Too good."},
		{score: []string{"2", "2"}, field: "score"},
		{score: []string{"2\x00"}, field: "score"},
		{score: []string{"2"}, code: []string{"b"}, field: "code"},
	} {
		got := d.Validate(Input{Values: url.Values{"score": tc.score, "code": tc.code}})
		if got.Valid() != (tc.field == "") || (tc.field != "" && got.Errors[tc.field] == "") || (tc.text != "" && got.Errors[tc.field] != tc.text) {
			t.Errorf("%v %v: %v", tc.score, tc.code, got.Errors)
		}
		if got.Valid() && got.Values["score"] != float64(2) {
			t.Errorf("stored value %v", got.Values["score"])
		}
	}
}

func TestCustomFieldSpam(t *testing.T) {
	free := codeType
	free.Choices = false
	d := New("note").Custom("note", free).MaxLinks(0)
	got := d.Validate(Input{Values: url.Values{"note": {"see https://example.com"}}})
	if got.Errors[FormError] == "" {
		t.Error("free text of an own type must pass the spam check")
	}
}

func TestCustomFieldRefused(t *testing.T) {
	noRender := FieldType{Name: "empty"}
	builtin := starsType
	builtin.Name = "text"
	name := starsType
	name.Name = "Bad Name"
	for i, build := range []func(){
		func() { New("x").Custom("a", noRender) },
		func() { New("x").Custom("a", builtin) },
		func() { New("x").Custom("a", name) },
		func() { New("x").Custom("a", codeType) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("case %d accepted", i)
				}
			}()
			build()
		}()
	}
}
