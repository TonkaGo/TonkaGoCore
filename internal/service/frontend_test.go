package service

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallFrontend(t *testing.T) {
	put := func(content string, parts ...string) {
		t.Helper()
		name := filepath.Join(parts...)
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dist, data := t.TempDir(), t.TempDir()
	static := filepath.Join(data, "static")
	put("old", static, "assets", "old.js")
	config := Config{DataDir: data}
	if err := config.InstallFrontend(); err != nil {
		t.Fatalf("without a build: %v", err)
	}
	config.FrontendDistDir = dist
	if err := config.InstallFrontend(); err == nil {
		t.Fatal("a missing build was accepted")
	}

	put("{}", dist, ".vite", "manifest.json")
	put("new", dist, "assets", "new.js")
	for range 2 { // Every start installs again.
		if err := config.InstallFrontend(); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range map[string]string{"manifest.json": "{}", "assets/new.js": "new", "assets/old.js": "old"} {
		if got, err := os.ReadFile(filepath.Join(static, name)); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v", name, got, err)
		}
	}
	for _, dir := range []string{static, filepath.Join(static, "assets")} {
		entries, _ := os.ReadDir(dir)
		if len(entries) != 2 {
			t.Errorf("%s holds %v", dir, entries)
		}
	}

	// A link must not lead the copy out of the static dir, or into the build.
	outside := t.TempDir()
	put("x", dist, "leak", "file")
	if err := os.Symlink(outside, filepath.Join(static, "leak")); err != nil {
		t.Skip("no links here")
	}
	if err := config.InstallFrontend(); err == nil {
		t.Error("a link out of the static dir was followed")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Errorf("written outside: %v", entries)
	}
	if err := os.RemoveAll(filepath.Join(dist, "leak")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/hostname", filepath.Join(dist, "secret")); err != nil {
		t.Fatal(err)
	}
	if err := config.InstallFrontend(); err == nil {
		t.Error("a link in the build was published")
	}
}
