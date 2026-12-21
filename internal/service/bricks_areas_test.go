package service

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseTemplateAreas(t *testing.T) {
	got := ParseTemplateAreas([]byte(`{{ .Doc.Editable.Area "content" }} {{ .Doc.Editable.Area "sidebar" (dict "x" 1) }} {{ .Doc.Editable.Area "content" }}`))
	want := []string{"content", "sidebar"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseTemplateAreas = %v, want %v", got, want)
	}
	if got := ParseTemplateAreas([]byte(`no areas here`)); got != nil {
		t.Fatalf("ParseTemplateAreas without placements = %v, want nil", got)
	}
	if got := ParseTemplateAreas([]byte(`{{ .Doc.Editable.Area "Bad Name!" }}`)); got != nil {
		t.Fatalf("ParseTemplateAreas invalid name = %v, want nil", got)
	}
}

func TestTemplateAreasFromDirs(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "themes")
	page := filepath.Join(dir, "site", "documents")
	if err := os.MkdirAll(page, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(page, "x.html"), []byte(`{{ .Doc.Editable.Area "testmain" }}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "secret.html"), []byte(`{{ .Doc.Editable.Area "secret" }}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := TemplateAreasFromDirs([]string{dir}, "site/documents/x.html"); !reflect.DeepEqual(got, []string{"testmain"}) {
		t.Fatalf("TemplateAreasFromDirs = %v, want [testmain]", got)
	}
	if got := TemplateAreasFromDirs([]string{dir}, "../secret.html"); got != nil {
		t.Fatalf("TemplateAreasFromDirs traversal = %v, want nil", got)
	}
	if got := TemplateAreasFromDirs([]string{dir}, "site/documents/missing.html"); got != nil {
		t.Fatalf("TemplateAreasFromDirs missing = %v, want nil", got)
	}
}

func TestStarterAreaNamesComeFromProject(t *testing.T) {
	for _, name := range []string{"site/documents/default.html", "site/documents/home.html"} {
		if TemplateAreasRegistered(name) {
			t.Fatalf("Core must not override the project areas for %s", name)
		}
	}
}
