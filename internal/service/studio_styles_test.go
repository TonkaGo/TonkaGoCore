package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseStudioStyles(t *testing.T) {
	config, err := parseStudioStyles(strings.NewReader(`studio:
  default: acme
  hide_builtin: true
  styles:
    - key: acme
      name: " Acme "
      accent: "#0a7d5a"
      dark: { bg: "#101815" }
`))
	if err != nil {
		t.Fatal(err)
	}
	if config.Default != "acme" || config.Styles[0].Name != "Acme" || config.Styles[0].Dark["bg"] != "#101815" {
		t.Fatalf("unexpected styles: %+v", config)
	}
	for name, source := range map[string]string{
		"unknown field":    "studio: {colour: x}",
		"unknown default":  "studio: {default: acme}",
		"hidden default":   `studio: {default: slate, hide_builtin: true, styles: [{key: a, name: A, accent: "#000000"}]}`,
		"nothing left":     "studio: {hide_builtin: true}",
		"css in a colour":  `studio: {styles: [{key: a, name: A, accent: "#000000;}"}]}`,
		"unknown colour":   `studio: {styles: [{key: a, name: A, accent: "#000000", light: {shadow: "#000000"}}]}`,
		"css in an extra":  `studio: {styles: [{key: a, name: A, accent: "#000000", light: {bg: "url(x)"}}]}`,
		"bad key":          `studio: {styles: [{key: "A b", name: A, accent: "#000000"}]}`,
		"missing name":     `studio: {styles: [{key: a, accent: "#000000"}]}`,
		"two of one style": `studio: {styles: [{key: a, name: A, accent: "#000000"}, {key: a, name: B, accent: "#000000"}]}`,
	} {
		if _, err := parseStudioStyles(strings.NewReader(source)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestLoadStudioStylesFile(t *testing.T) {
	t.Chdir(t.TempDir())
	if config, err := loadStudioStyles(); err != nil || len(config.Styles) != 0 {
		t.Fatalf("a missing default file is no error: %+v, %v", config, err)
	}
	path := filepath.Join(t.TempDir(), "studio.yaml")
	t.Setenv("TONKAGO_STUDIO_CONFIG", path)
	if _, err := loadStudioStyles(); err == nil {
		t.Fatal("an explicit file must exist")
	}
	if err := os.WriteFile(path, []byte("studio: {default: slate}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if config, err := loadStudioStyles(); err != nil || config.Default != "slate" {
		t.Fatalf("unexpected styles: %+v, %v", config, err)
	}
}

func TestStudioStyleEnvironment(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("TONKAGO_STUDIO_STYLE", "forest")
	config, err := loadStudioStyles()
	if err != nil || config.Default != "forest" || !config.Fixed {
		t.Fatalf("unexpected styles: %+v, %v", config, err)
	}
	t.Setenv("TONKAGO_STUDIO_STYLE", "missing")
	if _, err := loadStudioStyles(); err == nil {
		t.Fatal("an unknown style must stop the start")
	}
}
