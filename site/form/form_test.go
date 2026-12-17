package form

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func contactDefinition() *Definition {
	return New("contact").
		Text("name", Label("Name"), Required(), MaxLen(20)).
		Email("email", Label("E-Mail"), Required()).
		Number("age", Min(18), Max(99)).
		Select("topic", Choices("sales", "Sales", "support", "Support"), Required()).
		Checkboxes("channels", Choices("mail", "Mail", "phone", "Phone")).
		Checkbox("privacy", Required()).
		Textarea("message", MaxLen(200)).
		Text("zip", Pattern(`[0-9]{4}`, "4 digits"))
}

func validValues() url.Values {
	return url.Values{
		"name": {" Ada "}, "email": {"ada@example.com"}, "age": {"42,5"}, "topic": {"sales"},
		"channels": {"mail", "phone"}, "privacy": {"1"}, "message": {"Hi\r\nthere"}, "zip": {"8000"},
	}
}

func TestValidateTypesValues(t *testing.T) {
	result := contactDefinition().Validate(Input{Values: validValues(), Locale: Locale{Language: "de"}})
	if !result.Valid() {
		t.Fatalf("unexpected errors: %v", result.Errors)
	}
	if result.Values["name"] != "Ada" || result.Values["age"] != 42.5 || result.Values["privacy"] != true {
		t.Fatalf("typed values wrong: %#v", result.Values)
	}
	if channels := result.Values["channels"].([]string); len(channels) != 2 {
		t.Fatalf("channels = %v", channels)
	}
	values := validValues()
	values["channels"] = []string{"mail", "phone", "mail"}
	if contactDefinition().Validate(Input{Values: values}).Errors["channels"] == "" {
		t.Fatal("more values than choices accepted")
	}
	if result.Values["message"] != "Hi\nthere" {
		t.Fatalf("line endings not normalized: %q", result.Values["message"])
	}
}

func TestValidateRejects(t *testing.T) {
	cases := map[string]func(url.Values){
		"name":     func(v url.Values) { v.Set("name", "") },
		"email":    func(v url.Values) { v.Set("email", "Ada <ada@example.com>") },
		"age":      func(v url.Values) { v.Set("age", "12") },
		"topic":    func(v url.Values) { v.Set("topic", "other") },
		"privacy":  func(v url.Values) { v.Del("privacy") },
		"zip":      func(v url.Values) { v.Set("zip", "80000") },
		"channels": func(v url.Values) { v["channels"] = []string{"fax"} },
		"message":  func(v url.Values) { v.Set("message", strings.Repeat("x", 201)) },
	}
	for field, mutate := range cases {
		values := validValues()
		mutate(values)
		result := contactDefinition().Validate(Input{Values: values, Locale: Locale{Language: "de"}})
		if result.Errors[field] == "" {
			t.Errorf("%s: expected an error, got %v", field, result.Errors)
		}
	}
	values := validValues()
	values["name"] = []string{"a", "b"}
	if contactDefinition().Validate(Input{Values: values}).Errors["name"] == "" {
		t.Error("repeated single value accepted")
	}
	values = validValues()
	values.Set("name", "Ada\x00")
	if contactDefinition().Validate(Input{Values: values}).Errors["name"] == "" {
		t.Error("control character accepted")
	}
}

func TestSpamChecks(t *testing.T) {
	values := validValues()
	values.Set("message", "see https://a.example https://b.example www.c.example http://d.example")
	if contactDefinition().Validate(Input{Values: values}).Errors[FormError] == "" {
		t.Error("too many links accepted")
	}
	definition := contactDefinition().Block("Casino")
	values = validValues()
	values.Set("message", "best CASINO offers")
	if definition.Validate(Input{Values: values}).Errors[FormError] == "" {
		t.Error("blocked word accepted")
	}
}

func TestMessagesTranslateAndOverride(t *testing.T) {
	values := validValues()
	values.Set("name", "")
	translate := func(key string) string {
		if key == "form.required" {
			return "Pflichtfeld!"
		}
		return ""
	}
	result := contactDefinition().Validate(Input{Values: values, Locale: Locale{Language: "de", Translate: translate}})
	if result.Errors["name"] != "Pflichtfeld!" {
		t.Fatalf("site translation not used: %q", result.Errors["name"])
	}
	result = contactDefinition().Validate(Input{Values: values, Locale: Locale{Language: "fr-CH"}})
	if result.Errors["name"] != "Veuillez remplir ce champ." {
		t.Fatalf("base language not used: %q", result.Errors["name"])
	}
}

func multipartFiles(t *testing.T, field string, files map[string][]byte) map[string][]*multipart.FileHeader {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for name, data := range files {
		part, err := writer.CreateFormFile(field, name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write(data)
	}
	_ = writer.Close()
	request := httptest.NewRequest("POST", "/", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	if err := request.ParseMultipartForm(1 << 20); err != nil {
		t.Fatal(err)
	}
	return request.MultipartForm.File
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.Black)
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestFileUploads(t *testing.T) {
	definition := New("apply").File("cv", Required(), Accept("pdf", "png"), MaxSize(1024), MaxFiles(2))
	pdf := []byte("%PDF-1.7\nhello")

	result := definition.Validate(Input{Files: multipartFiles(t, "cv", map[string][]byte{"../../Lebenslauf Müller.PDF": pdf, "photo.png": pngBytes(t)})})
	if !result.Valid() {
		t.Fatalf("valid uploads refused: %v", result.Errors)
	}
	files := result.Values["cv"].([]File)
	names := []string{files[0].Filename, files[1].Filename}
	if !(containsString(names, "Lebenslauf-Mueller.pdf") && containsString(names, "photo.png")) {
		t.Fatalf("filenames not sanitized: %v", names)
	}

	bad := map[string]map[string][]byte{
		"type mismatch": {"cv.pdf": pngBytes(t)},
		"extension":     {"cv.svg": []byte("<svg/>")},
		"too large":     {"cv.pdf": append(pdf, bytes.Repeat([]byte("x"), 2048)...)},
		"too many":      {"a.pdf": pdf, "b.pdf": pdf, "c.pdf": pdf},
		"broken image":  {"x.png": []byte("\x89PNG\r\n\x1a\nbroken")},
	}
	for name, files := range bad {
		if definition.Validate(Input{Files: multipartFiles(t, "cv", files)}).Errors["cv"] == "" {
			t.Errorf("%s accepted", name)
		}
	}
	if definition.Validate(Input{}).Errors["cv"] == "" {
		t.Error("missing required file accepted")
	}
}

func TestRenderEscapesAndProtects(t *testing.T) {
	definition := contactDefinition().File("cv").RequireJS()
	state := RenderState{
		Token: "tok", Locale: Locale{Language: "de", Translate: func(key string) string {
			if key == "Name" {
				return "Ihr Name"
			}
			return ""
		}},
		Values:   url.Values{FieldForm: {"contact"}, "name": {`"><script>x</script>`}},
		Errors:   map[string]string{"name": "Bitte ausfüllen."},
		Honeypot: "website_abc", JSToken: "js123", Emitted: map[string]bool{},
	}
	html := string(definition.Render(state))
	for _, want := range []string{
		`enctype="multipart/form-data"`, `name="_csrf" value="tok"`, `name="website_abc"`, `data-js="js123"`,
		`&#34;&gt;&lt;script&gt;`, `Ihr Name`, `aria-invalid="true"`, `type="email"`, `required`, `accept=".pdf,.jpg,.jpeg,.png,.webp"`,
		`/_tonkago/forms.js`, `name="_js"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("render misses %q", want)
		}
	}
	if strings.Contains(html, "<script>x") {
		t.Fatal("value not escaped")
	}
	if strings.Count(string(definition.RenderEnd(state)), "forms.js") != 0 {
		t.Error("script emitted twice on one page")
	}
}

func TestCheckConfiguration(t *testing.T) {
	if err := New("a").Text("name").Mail(Mail{Document: "/emails/x", ToField: "name"}).Check(); err == nil {
		t.Error("non-email recipient field accepted")
	}
	if err := New("a").Text("name").Mail(Mail{Document: "/emails/x", To: []string{"a@b.ch"}, Attach: []string{"name"}}).Check(); err == nil {
		t.Error("attachment from a text field accepted")
	}
	if err := New("a").Redirect("https://evil.example").Check(); err == nil {
		t.Error("external redirect accepted")
	}
}

func TestFieldPartsComposeTheWholeField(t *testing.T) {
	definition := contactDefinition().File("cv")
	state := RenderState{
		Token: "tok", Locale: Locale{Language: "de"},
		Values:  url.Values{FieldForm: {"contact"}, "name": {"Eva"}},
		Errors:  map[string]string{"name": "Bitte ausfüllen."},
		Emitted: map[string]bool{},
	}
	for _, name := range []string{"name", "email", "cv"} {
		parts := definition.RenderParts(name, state)
		if parts == nil {
			t.Fatalf("%s: no parts", name)
		}
		whole := string(definition.RenderField(name, state))
		for label, piece := range map[string]string{"label": string(parts.Label), "widget": string(parts.Widget), "error": string(parts.Error)} {
			if piece == "" || !strings.Contains(whole, piece) {
				t.Errorf("%s: %s missing in the whole field", name, label)
			}
		}
		if strings.Contains(string(parts.Widget), "<label") {
			t.Errorf("%s: widget carries the label", name)
		}
	}
	parts := definition.RenderParts("name", state)
	if !strings.Contains(string(parts.Error), "Bitte ausfüllen.") || !parts.Invalid || parts.Value != "Eva" || !strings.Contains(parts.Class, "is-invalid") {
		t.Errorf("parts state wrong: %+v", parts)
	}
	if definition.RenderParts("unknown", state) != nil {
		t.Error("unknown field returned parts")
	}
}

func TestSameAsAndDateLimits(t *testing.T) {
	definition := New("signup").
		Text("password", Required()).
		Text("repeat", SameAs("password")).
		Date("start", MinDate("2026-01-10"), MaxDate("2026-12-31"))
	locale := Locale{Language: "en"}
	good := definition.Validate(Input{Values: url.Values{"password": {"abc"}, "repeat": {"abc"}, "start": {"2026-06-01"}}, Locale: locale})
	if !good.Valid() {
		t.Fatalf("valid submission rejected: %v", good.Errors)
	}
	bad := definition.Validate(Input{Values: url.Values{"password": {"abc"}, "repeat": {"abd"}, "start": {"2025-12-31"}}, Locale: locale})
	if bad.Errors["repeat"] == "" || bad.Errors["start"] == "" {
		t.Fatalf("errors missing: %v", bad.Errors)
	}
	if !strings.Contains(bad.Errors["start"], "2026-01-10") {
		t.Errorf("date message lacks the limit: %q", bad.Errors["start"])
	}
	late := definition.Validate(Input{Values: url.Values{"password": {"a"}, "repeat": {"a"}, "start": {"2027-01-01"}}, Locale: locale})
	if late.Errors["start"] == "" {
		t.Error("max date ignored")
	}
	html := string(definition.RenderField("start", RenderState{Locale: locale, Emitted: map[string]bool{}}))
	if !strings.Contains(html, `min="2026-01-10"`) || !strings.Contains(html, `max="2026-12-31"`) {
		t.Errorf("date constraints not rendered: %s", html)
	}
	if !strings.Contains(string(definition.RenderField("repeat", RenderState{Locale: locale, Emitted: map[string]bool{}})), "repeat") {
		t.Error("field not rendered")
	}
}
