package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/semver"
)

const (
	mainDir     = "cmd/tonkago"
	bundlesFile = mainDir + "/bundles.go"
)

// project is a website based on the Skeleton.
type project struct{ root string }

// findProject looks for the project in the current folder and above it.
func findProject() (project, error) {
	dir, err := os.Getwd()
	if err != nil {
		return project{}, err
	}
	for {
		module, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil {
			if _, uses := modules(module)[coreModule]; !uses {
				return project{}, fmt.Errorf("%s is no TonkaGo project: its go.mod does not require %s", dir, coreModule)
			}
			return project{root: dir}, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return project{}, errors.New("no project here: run the command in the folder of your website")
		}
		dir = parent
	}
}

func (p project) path(name string) string { return filepath.Join(p.root, filepath.FromSlash(name)) }

// run starts a program in the project folder and shows its output.
func (p project) run(ctx context.Context, name string, args ...string) error {
	command := exec.CommandContext(ctx, name, args...)
	command.Dir, command.Stdin, command.Stdout, command.Stderr = p.root, os.Stdin, os.Stdout, os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// output starts a program in the project folder and returns what it prints.
func (p project) output(ctx context.Context, name string, args ...string) (string, error) {
	command := exec.CommandContext(ctx, name, args...)
	command.Dir = p.root
	out, err := command.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (p project) require(ctx context.Context, names []string, trust bool) error {
	current, err := p.bundles()
	if err != nil {
		return err
	}
	wanted := slices.Clone(current)
	var get, added []string
	for _, name := range names {
		r, err := parseRequest(name)
		if err != nil {
			return err
		}
		if slices.Contains(wanted, r.path) {
			return fmt.Errorf("%s is installed already; raise it with: tonkago update %s", label(r.path), label(r.path))
		}
		if file, err := p.importedBy(r.path); err != nil {
			return err
		} else if file != "" {
			return fmt.Errorf("%s registers %s itself. Remove it there first, or leave it as it is", file, r.path)
		}
		if !official(r.path) && !trust {
			if err := confirm(fmt.Sprintf(`%s does not come from TonkaGo.
A bundle is part of the server: it can read and change the whole website, its
database and its passwords. Add it only when you trust its author.
Add it?`, r.path)); err != nil {
				return err
			}
		}
		wanted, added = append(wanted, r.path), append(added, label(r.path))
		get = append(get, r.path+"@"+r.version)
	}
	if err := p.register(ctx, wanted, get, "Add "+strings.Join(added, ", ")); err != nil {
		return err
	}
	fmt.Printf("\nAdded %s. Put it online with: bash scripts/update.sh\n", strings.Join(added, ", "))
	for _, name := range added {
		if repository := known[name]; repository != "" {
			fmt.Printf("Guide: https://%s%s\n", owner, repository)
		}
	}
	return nil
}

// confirm asks a question. Everything except yes means no.
func confirm(question string) error {
	fmt.Print(question + " [y/N] ")
	var answer string
	_, _ = fmt.Fscanln(os.Stdin, &answer)
	if answer = strings.ToLower(answer); answer != "y" && answer != "yes" {
		fmt.Println()
		return errors.New("nothing was changed")
	}
	return nil
}

func (p project) remove(ctx context.Context, names []string) error {
	wanted, err := p.bundles()
	if err != nil {
		return err
	}
	var removed []string
	for _, name := range names {
		r, err := parseRequest(name)
		if err != nil {
			return err
		}
		i := slices.Index(wanted, r.path)
		if i < 0 {
			if file, err := p.importedBy(r.path); err == nil && file != "" {
				return fmt.Errorf("%s registers %s itself. Remove it there", file, r.path)
			}
			return fmt.Errorf("%s is not installed", label(r.path))
		}
		wanted, removed = slices.Delete(wanted, i, i+1), append(removed, label(r.path))
	}
	if err := p.register(ctx, wanted, nil, "Remove "+strings.Join(removed, ", ")); err != nil {
		return err
	}
	fmt.Printf("\nRemoved %s. Put it online with: bash scripts/update.sh\nIts tables, objects and files stay, so that you can add it again.\n", strings.Join(removed, ", "))
	return nil
}

// register writes exactly these bundles into the project.
func (p project) register(ctx context.Context, bundles, get []string, message string) error {
	source, err := render(bundles)
	if err != nil {
		return err
	}
	return p.change(ctx, change{
		files:   []string{bundlesFile},
		edit:    func() error { return os.WriteFile(p.path(bundlesFile), source, 0o644) },
		get:     get,
		message: message,
	})
}

// change describes a new state of the project.
type change struct {
	files   []string                   // that edit writes
	edit    func() error               // optional
	get     []string                   // modules for go get
	approve func(lines []string) error // optional, sees the new versions before the build
	message string                     // of the commit
}

// change edits the project, raises the modules and builds the result. Every
// file goes back unless all steps succeed.
func (p project) change(ctx context.Context, c change) (err error) {
	files := append([]string{"go.mod", "go.sum", "Dockerfile"}, c.files...)
	git, err := p.gitClean(ctx, files...)
	if err != nil {
		return err
	}
	saved := map[string][]byte{}
	for _, name := range files {
		if saved[name], err = os.ReadFile(p.path(name)); err != nil {
			return err
		}
	}
	defer func() {
		if err == nil {
			return
		}
		for name, content := range saved {
			if e := os.WriteFile(p.path(name), content, 0o644); e != nil {
				err = errors.Join(err, e)
			}
		}
		err = fmt.Errorf("%w\nNothing was changed", err)
	}()

	if c.edit != nil {
		if err := c.edit(); err != nil {
			return err
		}
	}
	fmt.Println("Getting the modules ...")
	if err := p.tidy(ctx, saved["Dockerfile"], c.get); err != nil {
		return err
	}
	after, err := os.ReadFile(p.path("go.mod"))
	if err != nil {
		return err
	}
	dockerfile, err := p.matchDockerfile(ctx, saved["Dockerfile"], after)
	if err != nil {
		return err
	}
	if err := os.WriteFile(p.path("Dockerfile"), dockerfile, 0o644); err != nil {
		return err
	}
	lines := versionChanges(saved["go.mod"], after)
	if !bytes.Equal(dockerfile, saved["Dockerfile"]) {
		lines = append(lines, "Dockerfile: matching images")
	}
	for _, line := range lines {
		fmt.Println("  " + line)
	}
	if c.approve != nil {
		if err := c.approve(lines); err != nil {
			return err
		}
	}
	fmt.Println("Building the project ...")
	if err := p.build(ctx); err != nil {
		return err
	}
	if git {
		p.commit(ctx, c.message, files...)
	}
	return nil
}

// gitClean reports whether the project uses Git, and refuses to go on when
// the files have changes that are not committed.
func (p project) gitClean(ctx context.Context, files ...string) (bool, error) {
	if _, err := p.output(ctx, "git", "rev-parse", "--git-dir"); err != nil {
		return false, nil
	}
	dirty, err := p.output(ctx, "git", append([]string{"status", "--porcelain", "--"}, files...)...)
	if err != nil {
		return false, fmt.Errorf("git status: %w\n%s", err, dirty)
	}
	if dirty != "" {
		return false, fmt.Errorf("commit your changes first:\n%s", dirty)
	}
	return true, nil
}

// commit records the files. The change itself is done, so a failure is only
// reported.
func (p project) commit(ctx context.Context, message string, files ...string) {
	out, err := p.output(ctx, "git", append([]string{"add", "--"}, files...)...)
	if err == nil {
		out, err = p.output(ctx, "git", append([]string{"commit", "-q", "-m", message, "--"}, files...)...)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Commit %s yourself: %s\n", strings.Join(files, ", "), out)
	}
}

// tidy runs Go in the container that also builds the project, so that no Go
// is needed on this computer.
func (p project) tidy(ctx context.Context, dockerfile []byte, get []string) error {
	image := goImage.Find(dockerfile)
	if image == nil {
		return errors.New("the Dockerfile has no golang build stage")
	}
	args := []string{"run", "--rm", "-e", "HOME=/tmp", "-e", "GOTOOLCHAIN=auto", "-e", "GOWORK=off", "-e", "GOFLAGS=-mod=mod"}
	for _, name := range []string{"GOPROXY", "GOPRIVATE", "GONOSUMDB"} {
		if os.Getenv(name) != "" {
			args = append(args, "-e", name)
		}
	}
	if uid := os.Getuid(); uid >= 0 {
		args = append(args, "-u", strconv.Itoa(uid)+":"+strconv.Itoa(os.Getgid()))
	}
	script := "go mod tidy"
	if len(get) > 0 {
		script = `go get "$@" && go mod tidy`
	}
	args = append(args, "-v", p.root+":/project", "-w", "/project", string(image), "sh", "-c", script, "sh")
	if out, err := p.output(ctx, "docker", append(args, get...)...); err != nil {
		return fmt.Errorf("the modules cannot be loaded: %w\n%s", err, out)
	}
	return nil
}

// build builds the image and lets the new program compare the versions.
func (p project) build(ctx context.Context) error {
	temporary, err := os.MkdirTemp("", "tonkago-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(temporary) }()
	idFile := filepath.Join(temporary, "image")
	if err := p.run(ctx, "docker", "build", "--iidfile", idFile, "."); err != nil {
		return err
	}
	id, err := os.ReadFile(idFile)
	if err != nil {
		return err
	}
	args := []string{"run", "--rm", "--network", "none"}
	if _, err := os.Stat(p.path(".env")); err == nil {
		args = append(args, "--env-file", ".env")
	}
	if err := p.run(ctx, "docker", append(args, string(id), "version", "--check")...); err != nil {
		return fmt.Errorf("these versions do not fit together: %w", err)
	}
	return nil
}

// bundles reads the generated file and checks that the project uses it.
func (p project) bundles() ([]string, error) {
	source, err := os.ReadFile(p.path(bundlesFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	used, e := p.usesBundles()
	if e != nil {
		return nil, e
	}
	if err != nil || !used {
		return nil, fmt.Errorf(`this project does not load its bundles from %s yet. Prepare it once:

1. Pass the bundles in %s/main.go:
     tonkago.Run(os.Args[1:], os.Stdout, bundles()...)
   or, next to your own options:
     tonkago.Run(os.Args[1:], os.Stdout, append(bundles(), tonkago.WithActions(…))...)
2. Copy the file from the Skeleton:
     https://github.com/TonkaGo/skeleton/blob/master/%s
3. Commit both files`, bundlesFile, mainDir, bundlesFile)
	}
	return registered(source)
}

// usesBundles reports whether the main package calls bundles().
func (p project) usesBundles() (bool, error) {
	names, err := filepath.Glob(p.path(mainDir + "/*.go"))
	if err != nil {
		return false, err
	}
	for _, name := range names {
		if filepath.Base(name) == filepath.Base(bundlesFile) || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			return false, err
		}
		used := false
		ast.Inspect(file, func(node ast.Node) bool {
			if call, ok := node.(*ast.CallExpr); ok {
				if function, ok := call.Fun.(*ast.Ident); ok && function.Name == "bundles" {
					used = true
				}
			}
			return !used
		})
		if used {
			return true, nil
		}
	}
	return false, nil
}

// importedBy names the file of the project that imports the package by hand.
func (p project) importedBy(path string) (string, error) {
	found := ""
	err := filepath.WalkDir(p.root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name != p.root && (strings.HasPrefix(entry.Name(), ".") || slices.Contains([]string{"vendor", "node_modules", "var", "backups"}, entry.Name())) {
				return fs.SkipDir
			}
			return nil
		}
		relative, _ := filepath.Rel(p.root, name)
		relative = filepath.ToSlash(relative)
		if relative == bundlesFile || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			if value, _ := strconv.Unquote(spec.Path.Value); value == path {
				found = relative
				return fs.SkipAll
			}
		}
		return nil
	})
	return found, err
}

var (
	requirement = regexp.MustCompile(`(?m)^(?:require)?[ \t]*([a-zA-Z0-9.-]+\.[a-z]+/[^\s]+) (v[^\s]+)([ \t]*// indirect)?`)
	goDirective = regexp.MustCompile(`(?m)^go ([0-9.]+)$`)
	goImage     = regexp.MustCompile(`golang:[^\s]+`)
	goNumber    = regexp.MustCompile(`(golang:)[0-9.]+`)
	coreImage   = regexp.MustCompile(`(ghcr\.io/tonkago/core:)[^\s]+`)
	studioImage = regexp.MustCompile(`(ghcr\.io/tonkago/studio:)[^\s]+`)
	studioBuild = regexp.MustCompile(`(/TonkaGoStudio\.git#)[^\s]+`)
	commit      = regexp.MustCompile(`(?m)^[0-9a-f]{40}\b`)
)

// modules reads the versions from a go.mod: those the project names itself and
// the texts of the Studio, which stand for its version.
func modules(source []byte) map[string]string {
	versions := map[string]string{}
	for _, match := range requirement.FindAllSubmatch(source, -1) {
		if name := string(match[1]); len(match[3]) == 0 || name == textModule {
			versions[name] = string(match[2])
		}
	}
	return versions
}

// matchDockerfile sets the images to the versions in go.mod.
func (p project) matchDockerfile(ctx context.Context, dockerfile, module []byte) ([]byte, error) {
	versions := modules(module)
	set := func(pattern *regexp.Regexp, version string) {
		dockerfile = pattern.ReplaceAll(dockerfile, []byte("${1}"+version))
	}
	set(coreImage, semver.FromTag(versions[coreModule]))
	if studio := versions[textModule]; studio != "" {
		set(studioImage, semver.FromTag(studio))
		// Projects that build the Studio themselves use its commit.
		if studioBuild.Match(dockerfile) {
			out, err := p.output(ctx, "git", "ls-remote", "https://"+owner+"TonkaGoStudio", "refs/tags/"+studio)
			sha := commit.FindString(out)
			if err != nil || sha == "" {
				return nil, fmt.Errorf("the Studio has no version %s: %s", semver.FromTag(studio), out)
			}
			set(studioBuild, sha)
		}
	}
	if match := goDirective.FindSubmatch(module); match != nil {
		set(goNumber, string(match[1]))
	}
	return dockerfile, nil
}

// versionChanges lists the modules that differ between two go.mod files.
func versionChanges(before, after []byte) []string {
	old, current := modules(before), modules(after)
	var lines []string
	for name, version := range current {
		if old[name] == version {
			continue
		}
		from := "new"
		if old[name] != "" {
			from = semver.FromTag(old[name])
		}
		lines = append(lines, fmt.Sprintf("%s %s -> %s", display(name), from, semver.FromTag(version)))
	}
	for name, version := range old {
		if current[name] == "" {
			lines = append(lines, fmt.Sprintf("%s %s -> removed", display(name), semver.FromTag(version)))
		}
	}
	slices.Sort(lines)
	return lines
}

func display(module string) string {
	return string(bytes.TrimSuffix([]byte(strings.TrimPrefix(module, owner)), []byte("/translations")))
}
