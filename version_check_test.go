package tonkago

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type versionedBundle struct{ manifest BundleManifest }

func (b versionedBundle) Manifest() BundleManifest   { return b.manifest }
func (b versionedBundle) AdminHandler() http.Handler { return nil }

func TestCheckVersions(t *testing.T) {
	studio := func(content string) string {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "version.json"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	forms := BundleManifest{Key: "forms", Name: "Forms", Version: "1.0.0", MinStudio: "1.0.0-rc.4"}
	newCore := forms
	newCore.MinCore = "9999.1.0"
	for name, test := range map[string]struct {
		studio, texts string
		bundle        BundleManifest
		want          []string
	}{
		"matching":          {`{"version":"1.0.0-rc.6","min_core":"1.0.0-rc.13"}`, "1.0.0-rc.6", forms, nil},
		"calendar versions": {`{"version":"2026.12.0","min_core":"2026.12.0"}`, "2026.12.0", forms, nil},
		"no studio":         {``, "1.0.0-rc.6", forms, nil},
		"no minimum":        {`{"version":"1.0.0-rc.4"}`, "", forms, nil},
		"development texts": {`{"version":"1.0.0-rc.6"}`, "1.0.0-rc.6.0.20261230184017-485ed4b6ea0b", forms, nil},
		"studio needs core": {`{"version":"1.0.0-rc.6","min_core":"9999.1.0"}`, "", forms, []string{"Studio 1.0.0-rc.6 needs core 9999.1.0"}},
		"other texts":       {`{"version":"1.0.0-rc.6"}`, "1.0.0-rc.4", forms, []string{"same version (installed 1.0.0-rc.4)"}},
		"several problems":  {`{"version":"1.0.0-rc.1"}`, "", newCore, []string{"Forms needs core 9999.1.0", "needs studio 1.0.0-rc.4"}},
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			err := checkVersions(&out, studio(test.studio), test.texts, []Bundle{versionedBundle{test.bundle}})
			if (err != nil) != (test.want != nil) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
			for _, want := range test.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q misses %q", err, want)
				}
			}
			if !strings.Contains(out.String(), "core "+version) || !strings.Contains(out.String(), "forms 1.0.0") {
				t.Errorf("output = %q", out.String())
			}
		})
	}
}
