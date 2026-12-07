package service

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadWysiwygStyles(t *testing.T) {
	themesDir := t.TempDir()
	path := filepath.Join(themesDir, "site", "wysiwyg-styles.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"styles":[{"label":"Lead","tag":"p","class":"tonkago-rte-lead"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	styles, err := LoadWysiwygStyles(themesDir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	want := []WysiwygStyle{{Label: "Lead", Tag: "p", Class: "tonkago-rte-lead"}}
	if !reflect.DeepEqual(styles, want) {
		t.Fatalf("styles = %#v, want %#v", styles, want)
	}
}

func TestLoadWysiwygStylesMissingFileIsEmpty(t *testing.T) {
	styles, err := LoadWysiwygStyles(t.TempDir())
	if err != nil {
		t.Fatalf("load missing file: %v", err)
	}
	if len(styles) != 0 {
		t.Fatalf("styles = %#v, want empty", styles)
	}
}

func TestLoadWysiwygStylesRejectsUnsafeConfig(t *testing.T) {
	tests := []struct {
		name string
		json string
	}{
		{"unsafe class", `{"styles":[{"label":"Bad","tag":"p","class":"evil"}]}`},
		{"unsupported tag", `{"styles":[{"label":"Bad","tag":"script","class":"tonkago-rte-bad"}]}`},
		{"duplicate style", `{"styles":[{"label":"One","tag":"p","class":"tonkago-rte-note"},{"label":"Two","tag":"p","class":"tonkago-rte-note"}]}`},
		{"empty label", `{"styles":[{"label":" ","tag":"p","class":"tonkago-rte-note"}]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			themesDir := t.TempDir()
			path := filepath.Join(themesDir, "site", "wysiwyg-styles.json")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tt.json), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := LoadWysiwygStyles(themesDir)
			if err == nil || !strings.Contains(err.Error(), "parse wysiwyg styles") {
				t.Fatalf("error = %v, want parse error", err)
			}
		})
	}
}
