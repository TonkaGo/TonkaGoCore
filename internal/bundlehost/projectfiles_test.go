package bundlehost

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/editables"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func projectFilesFixture(t *testing.T) (*Host, string, string, *int) {
	t.Helper()
	root := t.TempDir()
	themes := filepath.Join(root, "templates")
	bricks := filepath.Join(root, "bricks")
	for _, dir := range []string{filepath.Join(themes, "site", "documents"), bricks} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(themes, "site", "layout.html"), []byte(`<main>{{ template "content" . }}</main>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "secret.env"), []byte("TOKEN=x"), 0o644); err != nil {
		t.Fatal(err)
	}
	reloads := 0
	types, err := editables.LoadAreaBricks(bricks, nil)
	if err != nil {
		t.Fatal(err)
	}
	host := &Host{key: "ai", projectFiles: &projectFiles{
		themesDir: themes, bricksDir: bricks, brickTypes: types,
		reload: func() error { reloads++; return nil },
	}}
	return host, themes, bricks, &reloads
}

func TestProjectFilesAllowlist(t *testing.T) {
	for path, want := range map[string]bool{
		"templates/site/layout.html":              true,
		"templates/site/documents/angebot.html":   true,
		"templates/site/assets/theme.css":         true,
		"templates/site/assets/slider.js":         true,
		"bricks/teaser/brick.json":                true,
		"bricks/teaser/render.html":               true,
		"bricks/teaser/teaser.css":                true,
		"templates/site/emails/x.html":            false,
		"templates/site/documents/../layout.html": false,
		"templates/site/documents/a/b.html":       false,
		"templates/site/assets/x.svg":             false,
		"bricks/Teaser/brick.json":                false,
		"bricks/teaser/sub/render.html":           false,
		"bricks/teaser/main.go":                   false,
		"cmd/tonkago/main.go":                     false,
		"controllers/default.go":                  false,
		".env":                                    false,
		"/etc/passwd":                             false,
	} {
		if got := validProjectFilePath(path); got != want {
			t.Errorf("%s: %v, want %v", path, got, want)
		}
	}
}

func TestProjectFilesApply(t *testing.T) {
	host, themes, bricks, reloads := projectFilesFixture(t)
	ctx := context.Background()
	admin := bundleaccess.FromUser(core.UserAccess{UserID: 1, IsAdmin: true})

	// Rights: no permission, system access.
	editor := bundleaccess.FromUser(core.UserAccess{UserID: 2})
	for _, access := range []bundle.Access{editor, bundleaccess.System("cron")} {
		err := host.ApplyProjectFiles(ctx, access, []bundle.ProjectFileChange{{Path: "templates/site/assets/theme.css", Content: "a{}"}})
		if !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("access %+v: %v", access, err)
		}
	}
	allowed := bundleaccess.FromUser(core.UserAccess{UserID: 3, GlobalPermissions: map[string]bool{service.PermissionThemeFiles: true}})
	if _, err := host.ProjectFiles(ctx, allowed); err != nil {
		t.Fatalf("permission holder: %v", err)
	}

	// Invalid changes write nothing (all or nothing).
	for name, changes := range map[string][]bundle.ProjectFileChange{
		"outside": {{Path: "../secret.env", Content: "x"}},
		"go":      {{Path: "controllers/x.go", Content: "package x"}},
		"parse": {
			{Path: "templates/site/assets/theme.css", Content: "body{}"},
			{Path: "templates/site/documents/kaputt.html", Content: `{{ define "content" }}{{ if }}{{ end }}`},
		},
		"brick key": {
			{Path: "bricks/teaser/brick.json", Content: `{"key":"other","label":"T","fields":[{"name":"x","type":"input"}]}`},
			{Path: "bricks/teaser/render.html", Content: `<p>x</p>`},
		},
		"brick field": {
			{Path: "bricks/teaser/brick.json", Content: `{"key":"teaser","label":"T","fields":[{"name":"x","type":"script"}]}`},
			{Path: "bricks/teaser/render.html", Content: `<p>x</p>`},
		},
		"binary":    {{Path: "templates/site/assets/theme.js", Content: "a\x00b"}},
		"too large": {{Path: "templates/site/assets/theme.js", Content: strings.Repeat("x", projectFileMaxSize+1)}},
	} {
		if err := host.ApplyProjectFiles(ctx, admin, changes); err == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
	if _, err := os.Stat(filepath.Join(themes, "site", "assets", "theme.css")); !errors.Is(err, os.ErrNotExist) || *reloads != 0 {
		t.Fatalf("rejected change left files behind (reloads %d): %v", *reloads, err)
	}

	// A valid change set: page template, theme CSS, new brick.
	err := host.ApplyProjectFiles(ctx, admin, []bundle.ProjectFileChange{
		{Path: "templates/site/documents/angebot.html", Content: `{{ define "content" }}<h1>{{ .Doc.Editable.Input "title" }}</h1>{{ end }}`},
		{Path: "templates/site/assets/theme.css", Content: "body{color:#222}"},
		{Path: "bricks/teaser/brick.json", Content: `{"key":"teaser","label":"Teaser","fields":[{"name":"title","type":"input"}],"css":["teaser.css"]}`},
		{Path: "bricks/teaser/render.html", Content: `<div class="teaser">{{ .Doc.Editable.Input "title" }}</div>`},
		{Path: "bricks/teaser/teaser.css", Content: ".teaser{padding:1rem}"},
	})
	if err != nil || *reloads != 1 {
		t.Fatalf("apply = %v, reloads %d", err, *reloads)
	}
	content, exists, err := host.ReadProjectFile(ctx, admin, "bricks/teaser/teaser.css")
	if err != nil || !exists || content != ".teaser{padding:1rem}" {
		t.Fatalf("read = %q %v %v", content, exists, err)
	}
	files, err := host.ProjectFiles(ctx, admin)
	if err != nil || len(files) != 6 {
		t.Fatalf("list = %v, %v", files, err)
	}
	for _, file := range files {
		if strings.Contains(file.Path, "secret") {
			t.Fatalf("listed outside file %s", file.Path)
		}
	}

	// Removing a brick: all its files go, the folder too.
	err = host.ApplyProjectFiles(ctx, admin, []bundle.ProjectFileChange{
		{Path: "bricks/teaser/brick.json", Delete: true},
		{Path: "bricks/teaser/render.html", Delete: true},
		{Path: "bricks/teaser/teaser.css", Delete: true},
	})
	if err != nil {
		t.Fatalf("delete brick: %v", err)
	}
	if _, err := os.Stat(filepath.Join(bricks, "teaser")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("brick folder still there: %v", err)
	}
	// Removing only brick.json would leave a broken folder.
	if err := host.ApplyProjectFiles(ctx, admin, []bundle.ProjectFileChange{
		{Path: "bricks/hero/brick.json", Content: `{"key":"hero","label":"Hero","fields":[{"name":"x","type":"input"}]}`},
		{Path: "bricks/hero/render.html", Content: `<div>hero</div>`},
	}); err != nil {
		t.Fatal(err)
	}
	if err := host.ApplyProjectFiles(ctx, admin, []bundle.ProjectFileChange{{Path: "bricks/hero/brick.json", Delete: true}}); err == nil {
		t.Fatal("brick without brick.json accepted")
	}
}

// A failure after the first write takes every file back.
func TestProjectFilesRestoreAfterFailure(t *testing.T) {
	admin := bundleaccess.FromUser(core.UserAccess{UserID: 1, IsAdmin: true})
	assets := func(themes, name string) string { return filepath.Join(themes, "site", "assets", name) }
	setup := func(t *testing.T) (*Host, string, string) {
		host, themes, bricks, _ := projectFilesFixture(t)
		if err := host.ApplyProjectFiles(context.Background(), admin, []bundle.ProjectFileChange{
			{Path: "templates/site/assets/theme.css", Content: "old{}"},
			{Path: "templates/site/assets/old.js", Content: "old()"},
		}); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(assets(themes, "old.js"), 0o640); err != nil {
			t.Fatal(err)
		}
		return host, themes, bricks
	}
	changes := []bundle.ProjectFileChange{
		{Path: "templates/site/assets/theme.css", Content: "new{}"},
		{Path: "bricks/teaser/brick.json", Content: `{"key":"teaser","label":"T","fields":[{"name":"title","type":"input"}]}`},
		{Path: "bricks/teaser/render.html", Content: `<p>x</p>`},
		{Path: "templates/site/assets/old.js", Delete: true},
	}
	check := func(t *testing.T, themes, bricks string) {
		t.Helper()
		if css, err := os.ReadFile(assets(themes, "theme.css")); err != nil || string(css) != "old{}" {
			t.Errorf("theme.css = %q, %v", css, err)
		}
		if js, err := os.ReadFile(assets(themes, "old.js")); err != nil || string(js) != "old()" {
			t.Errorf("old.js = %q, %v", js, err)
		}
		if info, err := os.Stat(assets(themes, "old.js")); err != nil || info.Mode().Perm() != 0o640 {
			t.Errorf("old.js mode = %v, %v", info, err)
		}
		if _, err := os.Stat(filepath.Join(bricks, "teaser")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("new brick left behind: %v", err)
		}
	}
	t.Run("reload", func(t *testing.T) {
		host, themes, bricks := setup(t)
		calls := 0
		host.projectFiles.reload = func() error {
			if calls++; calls == 1 {
				return errors.New("broken theme")
			}
			return nil
		}
		if err := host.ApplyProjectFiles(context.Background(), admin, changes); err == nil || calls != 2 {
			t.Fatalf("err = %v, reloads = %d", err, calls)
		}
		check(t, themes, bricks)
	})
	t.Run("write", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignores directory permissions")
		}
		host, themes, bricks := setup(t)
		locked := filepath.Join(themes, "site", "documents")
		if err := os.MkdirAll(locked, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(locked, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
		failing := append(slices.Clone(changes), bundle.ProjectFileChange{Path: "templates/site/documents/offer.html", Content: `{{ define "content" }}x{{ end }}`})
		if err := host.ApplyProjectFiles(context.Background(), admin, failing); err == nil {
			t.Fatal("write into a read-only folder succeeded")
		}
		check(t, themes, bricks)
	})
}

func TestProjectFilesRefusesSymlinkEscape(t *testing.T) {
	host, themes, _, _ := projectFilesFixture(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(themes, "site", "assets")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	admin := bundleaccess.FromUser(core.UserAccess{UserID: 1, IsAdmin: true})
	err := host.ApplyProjectFiles(context.Background(), admin, []bundle.ProjectFileChange{{Path: "templates/site/assets/theme.css", Content: "a{}"}})
	if err == nil {
		t.Fatal("write through symlink accepted")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("file written outside: %v", entries)
	}
}

func TestTemplateEditWithDelegatedPermission(t *testing.T) {
	host, _, _, _ := projectFilesFixture(t)
	access := bundleaccess.FromUser(core.UserAccess{UserID: 7, GlobalPermissions: map[string]bool{service.PermissionThemeFiles: true}})
	change := bundle.ProjectFileChange{Path: "templates/site/documents/delegated.html", Content: `{{ define "content" }}<h1>Updated</h1>{{ end }}`}
	if err := host.ApplyProjectFiles(t.Context(), access, []bundle.ProjectFileChange{change}); err != nil {
		t.Fatal(err)
	}
	if content, exists, err := host.ReadProjectFile(t.Context(), access, change.Path); err != nil || !exists || content != change.Content {
		t.Fatal(content, exists, err)
	}
	restricted := bundleaccess.FromUser(core.UserAccess{UserID: 7})
	if err := host.ApplyProjectFiles(t.Context(), restricted, []bundle.ProjectFileChange{change}); !errors.Is(err, core.ErrForbidden) {
		t.Fatal(err)
	}
}
