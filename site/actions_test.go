package site

import (
	"context"
	"net/url"
	"testing"
)

type newsController struct{ Controller }

func (newsController) List(c *Context) error {
	c.Set("page", c.Param("page"))
	return c.Render(Vars{"title": c.Document.Title, "headline": c.Text("headline")})
}

func (newsController) Detail(c *Context) error {
	if c.Param("slug") == "" {
		return c.NotFound()
	}
	if c.Param("slug") == "old" {
		return c.RedirectPermanent("/news/new")
	}
	c.Status(410)
	c.Header("X-Test", "1")
	return c.RenderView("site/documents/news/gone.html")
}

func (newsController) DetailSubmit(c *FormContext) error {
	if c.Field("email") == "" {
		c.Fail("email", "required")
		return nil
	}
	c.Flash("thanks")
	return nil
}

type legacyController struct{}

func (legacyController) EditablesTest(ctx context.Context, r DocumentRequest) (map[string]any, error) {
	return map[string]any{"ok": true}, nil
}

func (legacyController) EditablesTestForm(ctx context.Context, r DocumentFormRequest) (FormResult, error) {
	return FormResult{Flash: "legacy"}, nil
}

func registrationByKey(t *testing.T, registrations []Registration, key string) Registration {
	t.Helper()
	for _, registration := range registrations {
		if registration.Key == key {
			return registration
		}
	}
	t.Fatalf("registration %s missing", key)
	return Registration{}
}

func TestActionsContextStyle(t *testing.T) {
	registrations, err := Actions(newsController{})
	if err != nil {
		t.Fatal(err)
	}
	list := registrationByKey(t, registrations, "news-controller.list")
	if list.Template != "site/documents/list.html" || list.Form != nil {
		t.Fatalf("unexpected list registration: %+v", list)
	}
	values, err := list.Controller(context.Background(), DocumentRequest{
		Query:     url.Values{"page": {"2"}},
		Document:  DocumentInfo{Title: "News"},
		Editables: map[string]any{"headline": map[string]any{"text": "Hello"}},
	})
	if err != nil || values["page"] != "2" || values["title"] != "News" || values["headline"] != "Hello" {
		t.Fatalf("list values %v, %v", values, err)
	}

	detail := registrationByKey(t, registrations, "news-controller.detail")
	if detail.Form == nil {
		t.Fatal("DetailSubmit must pair with Detail")
	}
	response := NewResponse()
	if _, err := detail.Controller(context.Background(), DocumentRequest{Response: response}); err != nil || !response.IsNotFound() {
		t.Fatal("missing slug must answer 404")
	}
	response = NewResponse()
	_, _ = detail.Controller(context.Background(), DocumentRequest{Query: url.Values{"slug": {"old"}}, Response: response})
	if target, status, ok := response.RedirectTarget(); !ok || target != "/news/new" || status != 301 {
		t.Fatalf("redirect %q %d %v", target, status, ok)
	}
	response = NewResponse()
	_, _ = detail.Controller(context.Background(), DocumentRequest{Query: url.Values{"slug": {"x"}}, Response: response})
	if response.StatusCode() != 410 || response.Header().Get("X-Test") != "1" || response.View() != "site/documents/news/gone.html" || !response.Custom() {
		t.Fatalf("response %+v", response)
	}

	result, err := detail.Form(context.Background(), DocumentFormRequest{Values: url.Values{}})
	if err != nil || result.Errors["email"] != "required" {
		t.Fatalf("form errors %+v", result)
	}
	result, _ = detail.Form(context.Background(), DocumentFormRequest{Values: url.Values{"email": {"a@b.c"}}})
	if result.Flash != "thanks" || len(result.Errors) != 0 {
		t.Fatalf("form success %+v", result)
	}
}

func TestActionsLegacySignatures(t *testing.T) {
	registrations, err := Actions(&legacyController{})
	if err != nil {
		t.Fatal(err)
	}
	registration := registrationByKey(t, registrations, "legacy-controller.editables-test")
	if registration.Template != "site/documents/editables-test.html" || registration.Form == nil {
		t.Fatalf("legacy registration %+v", registration)
	}
	if _, err := NewRegistry(registrations); err != nil {
		t.Fatal(err)
	}
}

type emptyController struct{}

func TestActionsRejectsControllersWithoutActions(t *testing.T) {
	if _, err := Actions(emptyController{}); err == nil {
		t.Fatal("controller without actions accepted")
	}
	if _, err := Actions(42); err == nil {
		t.Fatal("non-struct accepted")
	}
}

func TestValidRedirect(t *testing.T) {
	for target, want := range map[string]bool{
		"/de/kontakt": true, "https://example.com/x": true, "//evil.test": false,
		"javascript:alert(1)": false, "/a\r\nSet-Cookie: x": false, "": false,
	} {
		if ValidRedirect(target) != want {
			t.Fatalf("ValidRedirect(%q) != %v", target, want)
		}
	}
}

func TestKebabCase(t *testing.T) {
	for in, want := range map[string]string{"EditablesTest": "editables-test", "HTMLPage": "html-page", "Default": "default"} {
		if got := kebabCase(in); got != want {
			t.Fatalf("kebabCase(%q) = %q, want %q", in, got, want)
		}
	}
}
