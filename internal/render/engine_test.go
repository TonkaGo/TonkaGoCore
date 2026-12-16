package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func tempRoot(t *testing.T, name string) string {
	t.Helper()
	return t.TempDir() + "/tonkago-render-" + name
}

func TestEmailTemplatesAreListedSeparately(t *testing.T) {
	engine, err := LoadTemplateEngine(fstest.MapFS{
		"site/documents/home.html":    {Data: []byte("document")},
		"site/emails/newsletter.html": {Data: []byte("email")},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	pages, emails := engine.DocumentTemplates(), engine.EmailTemplates()
	if len(pages) != 1 || pages[0].Name != "site/documents/home.html" || len(emails) != 1 || emails[0].Name != "site/emails/newsletter.html" {
		t.Fatalf("pages = %v, emails = %v", pages, emails)
	}
}

func TestUserTemplatesOverrideBuiltin(t *testing.T) {
	root := tempRoot(t, "override")
	builtin := filepath.Join(root, "builtin")
	user := filepath.Join(root, "user")
	if err := os.MkdirAll(filepath.Join(builtin, "admin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(user, "admin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(builtin, "admin", "login.html"), []byte("builtin {{ .Name }}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(user, "admin", "login.html"), []byte("user {{ .Name }}"), 0o644); err != nil {
		t.Fatal(err)
	}

	engine, err := LoadTemplateEngine(os.DirFS(builtin), user)
	if err != nil {
		t.Fatalf("load templates: %v", err)
	}
	rendered, err := engine.Render("admin/login.html", map[string]any{"Name": "x"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if rendered != "user x" {
		t.Fatalf("rendered = %q, want %q", rendered, "user x")
	}
}

func TestMissingUserDirectoryIsAllowed(t *testing.T) {
	root := tempRoot(t, "missing-user")
	builtin := filepath.Join(root, "builtin")
	if err := os.MkdirAll(builtin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(builtin, "page.html"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	engine, err := LoadTemplateEngine(os.DirFS(builtin), filepath.Join(root, "does-not-exist"))
	if err != nil {
		t.Fatalf("load templates: %v", err)
	}
	rendered, err := engine.Render("page.html", map[string]any{})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if rendered != "hello" {
		t.Fatalf("rendered = %q", rendered)
	}
}

func TestValuesAreEscaped(t *testing.T) {
	root := tempRoot(t, "escape")
	builtin := filepath.Join(root, "builtin")
	if err := os.MkdirAll(builtin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(builtin, "x.html"), []byte("{{ .Name }}"), 0o644); err != nil {
		t.Fatal(err)
	}
	engine, err := LoadTemplateEngine(os.DirFS(builtin), "")
	if err != nil {
		t.Fatalf("load templates: %v", err)
	}
	rendered, err := engine.Render("x.html", map[string]any{"Name": "<script>"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if strings.Contains(rendered, "<script>") {
		t.Fatalf("value must be escaped: %q", rendered)
	}
}
