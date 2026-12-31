package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// origin is a repository with bricks on this computer.
type origin struct {
	t   *testing.T
	dir string
}

func (o origin) git(args ...string) {
	o.t.Helper()
	command := exec.Command("git", append([]string{"-C", o.dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	if out, err := command.CombinedOutput(); err != nil {
		o.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (o origin) release(tag string, files map[string]string) {
	o.t.Helper()
	for name, content := range files {
		write(o.t, project{root: o.dir}, name, content)
	}
	o.git("add", "-A")
	o.git("commit", "-q", "--allow-empty", "-m", "release")
	if tag != "" {
		o.git("tag", tag)
	}
}

func brick(fields, css string) map[string]string {
	return map[string]string{
		"brick.json":  `{"settings":[{"name":"` + fields + `"}]}`,
		"render.html": `<b class="` + css + `">{{ .Doc.Editable.Input "title" }}</b>`,
	}
}

func files(bricks map[string]map[string]string) map[string]string {
	all := map[string]string{}
	for key, content := range bricks {
		for name, text := range content {
			all[key+"/"+name] = text
		}
	}
	return all
}

func brickSite(t *testing.T) (project, origin, origin) {
	t.Helper()
	p := site(t, "exit 1\n")
	home := origins(t)
	tonka, other := origin{t, filepath.Join(home, brickSource)}, origin{t, filepath.Join(home, "github.com/company/bricks")}
	for _, o := range []origin{tonka, other} {
		if err := os.MkdirAll(o.dir, 0o755); err != nil {
			t.Fatal(err)
		}
		o.git("init", "-q")
	}
	tonka.release("2026.12.0", files(map[string]map[string]string{"image": brick("folder", "a"), "gallery": brick("columns", "a"), "text": brick("x", "a")}))
	tonka.git("tag", "v1.202612.0")
	tonka.release("2027.1.0-rc.1", files(map[string]map[string]string{"image": brick("folder", "preview")}))
	other.release("", files(map[string]map[string]string{"map": brick("place", "a"), "image": brick("folder", "other")}))
	p.git("init", "-q")
	p.git("config", "user.name", "t")
	p.git("config", "user.email", "t@example.com")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "start")
	return p, tonka, other
}

func (p project) git(args ...string) string {
	out, err := exec.Command("git", append([]string{"-C", p.root}, args...)...).CombinedOutput()
	if err != nil {
		panic(string(out))
	}
	return string(out)
}

func origins(t *testing.T) string {
	home := t.TempDir()
	before := repositoryURL
	repositoryURL = func(source string) string { return filepath.Join(home, source) }
	t.Cleanup(func() { repositoryURL = before })
	return home
}

func answer(t *testing.T, text string) {
	t.Helper()
	name := filepath.Join(t.TempDir(), "in")
	if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	before := os.Stdin
	os.Stdin = file
	t.Cleanup(func() { os.Stdin = before; _ = file.Close() })
}

func (p project) do(t *testing.T, args ...string) error {
	t.Helper()
	err := p.bricks(context.Background(), args)
	if dirty := p.git("status", "--porcelain"); dirty != "" {
		t.Errorf("%v left %s", args, dirty)
	}
	return err
}

func mustContain(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error = %v, want %q", err, want)
	}
}

func class(t *testing.T, p project, key, want string) {
	t.Helper()
	if got := read(t, p, "bricks/"+key+"/render.html"); !strings.Contains(got, `"`+want+`"`) {
		t.Errorf("%s = %s, want class %s", key, got, want)
	}
}

func TestAddBricks(t *testing.T) {
	p, _, _ := brickSite(t)
	if err := p.do(t, "add", "image"); err != nil {
		t.Fatal(err)
	}
	class(t, p, "image", "a") // the newest version, not the preview
	lock, err := p.readLock()
	if err != nil || lock["image"].Version != "2026.12.0" || len(lock) != 1 {
		t.Fatalf("lock = %v, %v", lock, err)
	}
	mustContain(t, p.do(t, "add", "missing"), "has no brick")
	mustContain(t, p.do(t, "add", "../image"), "is no repository")
	mustContain(t, p.do(t, "add", "github.com/company/bricks@9.9.9", "--trust"), "has no version")

	answer(t, "n\n")
	mustContain(t, p.do(t, "add", "github.com/company/bricks", "map"), "nothing was changed")
	mustContain(t, p.do(t, "add", "github.com/company/bricks", "image", "--trust"), "another brick")
	if err := p.do(t, "add", "github.com/company/bricks", "--trust"); err != nil {
		t.Fatal(err)
	}
	class(t, p, "image", "a") // a brick with the same name stays
	if lock, _ := p.readLock(); len(lock["map"].Version) != 40 {
		t.Errorf("map = %+v", lock["map"])
	}
	if err := p.do(t, "list"); err != nil {
		t.Fatal(err)
	}
}

func TestAddTakesOverCopies(t *testing.T) {
	p, _, _ := brickSite(t)
	for name, content := range brick("folder", "a") {
		write(t, p, "bricks/image/"+name, strings.ReplaceAll(content, "\n", "\r\n"))
	}
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "by hand")
	if err := p.do(t, "add"); err != nil {
		t.Fatal(err)
	}
	if lock, _ := p.readLock(); len(lock) != 3 {
		t.Errorf("lock = %v", lock)
	}
}

func TestUpdateBricks(t *testing.T) {
	p, tonka, _ := brickSite(t)
	if err := p.do(t, "add"); err != nil {
		t.Fatal(err)
	}
	write(t, p, "bricks/text/render.html", `<b class="mine">{{ .Doc.Editable.Input "title" }}</b>`)
	write(t, p, "bricks/own/brick.json", `{}`)
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "mine")
	if err := p.do(t, "update"); err != nil {
		t.Fatal(err)
	}

	tonka.release("2026.12.1", files(map[string]map[string]string{"image": brick("folder", "b"), "gallery": brick("rows", "b"), "text": brick("x", "b")}))
	before := p.git("rev-parse", "HEAD")
	if err := p.do(t, "update", "--check"); err != nil || p.git("rev-parse", "HEAD") != before {
		t.Fatalf("--check changed the project: %v", err)
	}
	answer(t, "n\n")
	if err := p.do(t, "update"); err != nil {
		t.Fatal(err)
	}
	class(t, p, "image", "b")   // untouched: updated
	class(t, p, "gallery", "a") // loses a field: only after a yes
	class(t, p, "text", "mine") // changed: stays
	answer(t, "y\n")
	if err := p.do(t, "update", "gallery"); err != nil {
		t.Fatal(err)
	}
	class(t, p, "gallery", "b")

	// A security fix cannot be overlooked in a changed brick.
	tonka.release("2026.12.2", map[string]string{"security.json": `{"text":"2026.12.2","image":"2026.12.1"}`, "text/render.html": brick("x", "c")["render.html"]})
	mustContain(t, p.do(t, "update"), "known security hole: text")
	mustContain(t, p.do(t, "update", "--check"), "known security hole: text")
	class(t, p, "text", "mine")
	mustContain(t, p.do(t, "update", "--replace"), "needs the names")
	mustContain(t, p.do(t, "update", "own"), "not installed by this tool")
	if err := p.do(t, "update", "text", "--replace"); err != nil {
		t.Fatal(err)
	}
	class(t, p, "text", "c")
	if err := p.do(t, "update"); err != nil {
		t.Fatal(err)
	}
}

func TestBricksRefuse(t *testing.T) {
	p, tonka, _ := brickSite(t)
	if err := os.Symlink("/etc/passwd", filepath.Join(tonka.dir, "image/link")); err != nil {
		t.Fatal(err)
	}
	tonka.release("2026.12.1", nil)
	mustContain(t, p.do(t, "add", "image"), "no regular file")
	if p.hasBrick("image") {
		t.Error("the brick was copied")
	}
	write(t, p, "bricks/note.txt", "x")
	if err := p.bricks(context.Background(), []string{"add", "text"}); err == nil || !strings.Contains(err.Error(), "commit your changes first") {
		t.Errorf("uncommitted changes = %v", err)
	}
}
