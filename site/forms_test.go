package site

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"net/url"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/site/form"
)

type fakeGuard struct{ verdict form.Verdict }

func (g fakeGuard) Check(context.Context, *form.Definition, url.Values) form.Verdict {
	return g.verdict
}

type fakeFormObjects struct {
	FormObjects
	folders []string
	created []NewObject
	updated map[int64]map[string]any
	current *Object
}

func (f *fakeFormObjects) EnsureFolder(_ context.Context, path string) (int64, error) {
	f.folders = append(f.folders, path)
	return 7, nil
}
func (f *fakeFormObjects) UniqueKey(_ context.Context, _ *int64, base string) (string, error) {
	return base, nil
}
func (f *fakeFormObjects) Create(_ context.Context, input NewObject) (CreatedObject, error) {
	f.created = append(f.created, input)
	return CreatedObject{ID: 99, Key: input.Key, Path: "/Anfragen/" + input.Key}, nil
}
func (f *fakeFormObjects) ByID(context.Context, int64) (*Object, error) { return f.current, nil }
func (f *fakeFormObjects) Update(_ context.Context, id int64, data map[string]any) error {
	if f.updated == nil {
		f.updated = map[int64]map[string]any{}
	}
	f.updated[id] = data
	return nil
}

type fakeEmail struct{ sent []EmailMessage }

func (f *fakeEmail) Send(_ context.Context, message EmailMessage) (EmailReceipt, error) {
	f.sent = append(f.sent, message)
	return EmailReceipt{LogID: 1}, nil
}

func requestFor(values url.Values, verdict form.Verdict, objects *fakeFormObjects, email *fakeEmail) *FormContext {
	return NewFormContext(context.Background(), DocumentFormRequest{
		DocumentID: 1, Path: "/kontakt", Language: "de", Values: values,
		Document: DocumentInfo{Title: "Kontakt"},
		Objects:  objects, Email: email, Guard: fakeGuard{verdict: verdict},
	})
}

var handleForm = form.New("contact").
	Text("name", form.Label("Name"), form.Required()).
	Email("email", form.Required()).
	Select("topic", form.Choices("sales", "Verkauf"), form.MapTo("subject")).
	Number("budget").
	Checkbox("privacy", form.Required(), form.MapTo("-")).
	SaveObject("contact_request", "/Anfragen/{year}", form.KeyFrom("name")).
	Mail(form.Mail{Document: "/emails/anfrage", To: []string{"office@example.com"}, ReplyToField: "email"}).
	Mail(form.Mail{DocumentID: 5, ToField: "email"}).
	Flash("Danke!").Redirect("/danke")

func handleValues() url.Values {
	return url.Values{form.FieldForm: {"contact"}, "name": {"Ada Lovelace"}, "email": {"ada@example.com"},
		"topic": {"sales"}, "budget": {"1500"}, "privacy": {"1"}}
}

func TestHandleStoresAndMails(t *testing.T) {
	objects, email := &fakeFormObjects{}, &fakeEmail{}
	c := requestFor(handleValues(), form.Verdict{}, objects, email)
	if err := c.Handle(handleForm); err != nil {
		t.Fatal(err)
	}
	if result := c.Result(); result.Flash != "Danke!" || result.Redirect != "/danke" || len(result.Errors) > 0 {
		t.Fatalf("result = %+v", result)
	}
	if len(objects.created) != 1 {
		t.Fatalf("objects = %+v", objects.created)
	}
	created := objects.created[0]
	if created.Key != "ada-lovelace" || created.ClassKey != "contact_request" || !strings.HasPrefix(objects.folders[0], "/Anfragen/20") {
		t.Fatalf("object target wrong: %+v %v", created, objects.folders)
	}
	if _, stored := created.Data["privacy"]; stored || created.Data["subject"] != "sales" {
		t.Fatalf("mapping wrong: %#v", created.Data)
	}
	if _, isNumber := created.Data["budget"].(json.Number); !isNumber {
		t.Fatalf("number not normalized: %#v", created.Data["budget"])
	}
	if len(email.sent) != 2 {
		t.Fatalf("mails = %d", len(email.sent))
	}
	office := email.sent[0]
	if office.DocumentPath != "/emails/anfrage" || office.ReplyTo[0] != "ada@example.com" || office.Data["topic"] != "Verkauf" || office.Data["object_id"] != "99" {
		t.Fatalf("office mail = %+v", office)
	}
	if table, ok := office.Data["all_fields"].(template.HTML); !ok || !strings.Contains(string(table), "Ada Lovelace") {
		t.Fatalf("all_fields = %#v", office.Data["all_fields"])
	}
	if email.sent[1].Recipients[0] != "ada@example.com" {
		t.Fatalf("confirmation recipient = %v", email.sent[1].Recipients)
	}
}

func TestHandleBotIsSilent(t *testing.T) {
	objects, email := &fakeFormObjects{}, &fakeEmail{}
	c := requestFor(handleValues(), form.Verdict{Bot: true, Reason: "honeypot"}, objects, email)
	if err := c.Handle(handleForm); err != nil {
		t.Fatal(err)
	}
	if c.Result().Flash != "Danke!" || len(objects.created) > 0 || len(email.sent) > 0 {
		t.Fatalf("bot processed: %+v %d %d", c.Result(), len(objects.created), len(email.sent))
	}
}

func TestHandleRefusals(t *testing.T) {
	objects, email := &fakeFormObjects{}, &fakeEmail{}
	c := requestFor(handleValues(), form.Verdict{Error: "too_fast"}, objects, email)
	_ = c.Handle(handleForm)
	if c.Result().Errors[form.FormError] == "" || len(objects.created) > 0 {
		t.Fatalf("time trap ignored: %+v", c.Result())
	}
	values := handleValues()
	values.Del("privacy")
	c = requestFor(values, form.Verdict{}, objects, email)
	_ = c.Handle(handleForm)
	if c.Result().Errors["privacy"] == "" || len(email.sent) > 0 {
		t.Fatalf("missing consent accepted: %+v", c.Result())
	}
	values = handleValues()
	values.Set(form.FieldForm, "other")
	c = requestFor(values, form.Verdict{}, objects, email)
	_ = c.Handle(handleForm)
	if c.Result().Errors[form.FormError] == "" {
		t.Fatal("submission of another form accepted")
	}
	c = requestFor(handleValues(), form.Verdict{}, objects, email)
	c.Guard = nil
	if err := c.Handle(handleForm); err == nil {
		t.Fatal("missing guard did not fail closed")
	}
}

func TestHandleBeforeHookAndBoundObject(t *testing.T) {
	definition := form.New("profile").Text("city").
		Before(func(_ context.Context, s *form.Submission) error {
			if s.String("city") == "Atlantis" {
				s.Fail("city", "Unbekannt")
			}
			return nil
		})
	objects := &fakeFormObjects{current: &Object{ID: 3, Path: "/Mitglieder/ada", Data: map[string]any{"name": "Ada", "city": "Bern"}}}
	c := requestFor(url.Values{form.FieldForm: {"profile"}, "city": {"Atlantis"}}, form.Verdict{}, objects, &fakeEmail{})
	_ = c.Handle(definition, WithObject(3))
	if c.Result().Errors["city"] != "Unbekannt" || objects.updated != nil {
		t.Fatalf("hook failure ignored: %+v", c.Result())
	}
	c = requestFor(url.Values{form.FieldForm: {"profile"}, "city": {"Zürich"}}, form.Verdict{}, objects, &fakeEmail{})
	if err := c.Handle(definition, WithObject(3)); err != nil {
		t.Fatal(err)
	}
	if got := objects.updated[3]; got["name"] != "Ada" || got["city"] != "Zürich" {
		t.Fatalf("bound object not merged: %#v", got)
	}
}

func TestContextFormPrefillsFromObject(t *testing.T) {
	objects := &fakeFormObjects{current: &Object{ID: 3, Data: map[string]any{"subject": "sales"}}}
	c := NewContext(context.Background(), DocumentRequest{Objects: objects})
	if err := c.Form(handleForm, WithObject(3), WithValues(map[string]any{"name": "Ada"})); err != nil {
		t.Fatal(err)
	}
	uses := c.Response.Forms()
	if len(uses) != 1 || uses[0].Prefill["topic"] != "sales" || uses[0].Prefill["name"] != "Ada" {
		t.Fatalf("prefill = %+v", uses)
	}
}

type brokenEmail struct{}

func (brokenEmail) Send(context.Context, EmailMessage) (EmailReceipt, error) {
	return EmailReceipt{}, errors.New("no SMTP")
}

func TestOptionalMail(t *testing.T) {
	for _, optional := range []bool{true, false} {
		d := form.New("note").Text("name").Mail(form.Mail{Document: "/emails/note", Optional: optional})
		c := requestFor(url.Values{form.FieldForm: {"note"}, "name": {"Ada"}}, form.Verdict{}, &fakeFormObjects{}, nil)
		c.Email = brokenEmail{}
		if err := c.Handle(d); (err == nil) != optional {
			t.Errorf("optional=%v: %v", optional, err)
		}
	}
}

type workingObjects struct {
	fakeFormObjects
	working map[string]any
}

func (w *workingObjects) WorkingData(context.Context, int64) (map[string]any, error) {
	return w.working, nil
}

// The published view in one language is not the base of an update.
func TestBoundObjectUpdatesWorkingData(t *testing.T) {
	objects := &workingObjects{working: map[string]any{"name": map[string]any{"de": "Ada", "en": "Ada E."}, "job": "draft"}}
	objects.current = &Object{ID: 3, Data: map[string]any{"name": "Ada", "job": "live"}}
	c := NewFormContext(context.Background(), DocumentFormRequest{Values: url.Values{form.FieldForm: {"profile"}, "city": {"Chur"}}, Objects: objects, Guard: fakeGuard{}})
	if err := c.Handle(form.New("profile").Text("city"), WithObject(3)); err != nil {
		t.Fatal(err)
	}
	got := objects.updated[3]
	if _, localized := got["name"].(map[string]any); !localized || got["job"] != "draft" || got["city"] != "Chur" {
		t.Fatalf("updated = %#v", got)
	}
}
