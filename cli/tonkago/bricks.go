package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/semver"
)

const (
	bricksDir   = "bricks"
	bricksLock  = bricksDir + "/bricks.lock"
	brickSource = owner + "TonkaGoBricks"
)

// installedBrick is the origin of a copied brick. Bricks without an entry
// belong to the project alone.
type installedBrick struct {
	Source  string `json:"source"`
	Version string `json:"version"` // tag, or commit of a repository without versions
	Hash    string `json:"hash"`    // of the files as they were copied
}

// checkout is a version of a repository with bricks on this computer.
type checkout struct {
	source, version, dir string
	bricks               []string
	security             map[string]string
}

var (
	repositoryPath = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*(\.[a-z0-9-]+)+/[A-Za-z0-9_][A-Za-z0-9_.-]*/[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
	brickKey       = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
	// repositoryURL is replaced in tests.
	repositoryURL = func(source string) string { return "https://" + source + ".git" }
)

func (p project) bricks(ctx context.Context, args []string) error {
	action := "list"
	if len(args) > 0 {
		action, args = args[0], args[1:]
	}
	flags := flag.NewFlagSet("bricks "+action, flag.ContinueOnError)
	flags.Usage = func() { fmt.Println(usage) }
	var trust, check, replace bool
	switch action {
	case "list":
	case "add":
		flags.BoolVar(&trust, "trust", false, "add bricks of another author without asking")
	case "update":
		flags.BoolVar(&check, "check", false, "show the changes only")
		flags.BoolVar(&replace, "replace", false, "also replace the named bricks when you changed them")
	default:
		return fmt.Errorf("unknown command %q\n\n%s", "bricks "+action, usage)
	}
	names, err := parseArguments(flags, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	switch action {
	case "add":
		return p.addBricks(ctx, names, trust)
	case "update":
		return p.updateBricks(ctx, names, check, replace)
	}
	if len(names) > 0 {
		return errors.New("bricks list takes no names")
	}
	return p.listBricks(ctx)
}

func (p project) listBricks(ctx context.Context) error {
	lock, err := p.readLock()
	if err != nil {
		return err
	}
	source, done, err := p.fetch(ctx, brickSource, "")
	if err != nil {
		return err
	}
	defer done()
	entries, err := os.ReadDir(p.path(bricksDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	keys := slices.Clone(source.bricks)
	for _, entry := range entries {
		if p.hasBrick(entry.Name()) && !slices.Contains(keys, entry.Name()) {
			keys = append(keys, entry.Name())
		}
	}
	slices.Sort(keys)
	for _, key := range keys {
		state := "available"
		if p.hasBrick(key) {
			state = "your own"
			if entry, ok := lock[key]; ok {
				state = "installed, " + semver.FromTag(entry.Version)
				if entry.Source != brickSource {
					state += " of " + entry.Source
				}
				if hash, err := hashBrick(p.path(bricksDir + "/" + key)); err != nil {
					return err
				} else if hash != entry.Hash {
					state += ", changed by you"
				}
			}
		}
		fmt.Printf("  %-20s %s\n", key, state)
	}
	return nil
}

func (p project) addBricks(ctx context.Context, names []string, trust bool) error {
	source, version := brickSource, ""
	if len(names) > 0 && strings.Contains(names[0], "/") {
		var pinned bool
		source, version, pinned = strings.Cut(names[0], "@")
		if !repositoryPath.MatchString(source) || pinned && !goVersion.MatchString(version) {
			return fmt.Errorf("%q is no repository such as github.com/company/bricks", names[0])
		}
		names = names[1:]
	}
	for _, key := range names {
		if !brickKey.MatchString(key) {
			return fmt.Errorf("%q is no brick; name a repository first, then its bricks", key)
		}
	}
	lock, err := p.readLock()
	if err != nil {
		return err
	}
	if !official(source) && !trust {
		if err := confirm(fmt.Sprintf(`%s does not come from TonkaGo.
A brick can bring scripts that run for visitors and in the preview of the
Studio. Add bricks only when you trust their author.
Add them?`, source)); err != nil {
			return err
		}
	}
	from, done, err := p.fetch(ctx, source, version)
	if err != nil {
		return err
	}
	defer done()
	all := len(names) == 0
	if all {
		names = from.bricks
	}
	copied := map[string]string{}
	adopted := false
	for _, key := range names {
		if copied[key] != "" {
			continue
		}
		if !slices.Contains(from.bricks, key) {
			return fmt.Errorf("%s has no brick %q; it has %s", source, key, strings.Join(from.bricks, ", "))
		}
		hash, err := hashBrick(filepath.Join(from.dir, key))
		if err != nil {
			return err
		}
		if !p.hasBrick(key) {
			lock[key] = installedBrick{source, from.version, hash}
			copied[key] = filepath.Join(from.dir, key)
			continue
		}
		entry, known := lock[key]
		if known && entry.Source == source {
			fmt.Printf("  %s is installed already; raise it with: tonkago bricks update %s\n", key, key)
			continue
		}
		// A copy made by hand can take part in updates from now on.
		if mine, err := hashBrick(p.path(bricksDir + "/" + key)); err != nil {
			return err
		} else if !known && mine == hash {
			lock[key], adopted = installedBrick{source, from.version, hash}, true
			fmt.Printf("  %s is there already and receives updates from now on\n", key)
			continue
		}
		if !all {
			return fmt.Errorf("the project has another brick %q already; nothing was changed", key)
		}
		fmt.Printf("  %s stays: the project has its own brick with this name\n", key)
	}
	if len(copied) == 0 && !adopted {
		fmt.Println("Nothing to add.")
		return nil
	}
	keys := strings.Join(slices.Sorted(maps.Keys(copied)), ", ")
	message := "Record the origin of the bricks"
	if len(copied) > 0 {
		message = "Add bricks " + keys
	}
	if err := p.writeBricks(ctx, copied, lock, message); err != nil {
		return err
	}
	if len(copied) > 0 {
		fmt.Printf("Added %s. Put it online with: bash scripts/update.sh\n", keys)
	}
	return nil
}

func (p project) updateBricks(ctx context.Context, names []string, check, replace bool) error {
	lock, err := p.readLock()
	if err != nil {
		return err
	}
	if replace && len(names) == 0 {
		return errors.New("--replace needs the names of the bricks")
	}
	for _, key := range names {
		if _, ok := lock[key]; !ok || !p.hasBrick(key) {
			return fmt.Errorf("the brick %q was not installed by this tool", key)
		}
	}
	keys := names
	if len(keys) == 0 {
		keys = slices.Sorted(maps.Keys(lock))
	}
	sources := map[string]checkout{}
	changed := map[string]string{}
	var unsafe []string
	forgotten := false
	for _, key := range keys {
		entry := lock[key]
		if !p.hasBrick(key) {
			// The folder was deleted by hand.
			delete(lock, key)
			forgotten = true
			continue
		}
		from, ok := sources[entry.Source]
		if !ok {
			var done func()
			if from, done, err = p.fetch(ctx, entry.Source, ""); err != nil {
				return err
			}
			defer done()
			sources[entry.Source] = from
		}
		if !slices.Contains(from.bricks, key) {
			fmt.Printf("  %s stays: %s no longer has it\n", key, entry.Source)
			continue
		}
		folder := filepath.Join(from.dir, key)
		hash, err := hashBrick(folder)
		if err != nil {
			return err
		}
		mine, err := hashBrick(p.path(bricksDir + "/" + key))
		if err != nil {
			return err
		}
		if mine == hash || entry.Hash == hash && !replace {
			continue // up to date, or changed by the project alone
		}
		step := semver.FromTag(entry.Version) + " -> " + semver.FromTag(from.version)
		fix := ""
		if closed := from.security[key]; closed != "" && semver.Compare(entry.Version, closed) < 0 {
			fix = " [closes a security hole]"
		}
		if mine != entry.Hash && !replace {
			fmt.Printf("  %s stays, you changed it: %s%s\n    compare: https://%s/compare/%s...%s\n", key, step, fix, entry.Source, entry.Version, from.version)
			if fix != "" {
				unsafe = append(unsafe, key)
			}
			continue
		}
		lost, err := lostFields(p.path(bricksDir+"/"+key), folder)
		if err != nil {
			return err
		}
		if len(lost) > 0 {
			fmt.Printf("  %s %s%s\n    without the fields: %s. Their content is no longer shown.\n", key, step, fix, quoted(lost))
			if !check && !replace {
				if err := confirm("Update " + key + "?"); err != nil {
					fmt.Printf("  %s stays\n", key)
					if fix != "" {
						unsafe = append(unsafe, key)
					}
					continue
				}
			}
		} else {
			fmt.Printf("  %s %s%s\n", key, step, fix)
		}
		lock[key] = installedBrick{entry.Source, from.version, hash}
		changed[key] = folder
	}
	if len(changed) == 0 && !forgotten {
		fmt.Println("Nothing to update.")
	} else if !check {
		updated := strings.Join(slices.Sorted(maps.Keys(changed)), ", ")
		message := "Update bricks " + updated
		if len(changed) == 0 {
			message = "Forget deleted bricks"
		}
		if err := p.writeBricks(ctx, changed, lock, message); err != nil {
			return err
		}
		if len(changed) > 0 {
			fmt.Printf("Updated %s. Look at your pages, then put it online with: bash scripts/update.sh\n", updated)
		}
	}
	if len(unsafe) > 0 {
		return fmt.Errorf("still open to a known security hole: %s. Take over the change by hand, or replace your version with: tonkago bricks update %s --replace", strings.Join(unsafe, ", "), strings.Join(unsafe, " "))
	}
	return nil
}

// quoted lists names from a repository. A name must not control the terminal.
func quoted(names []string) string {
	var list []string
	for _, name := range names {
		list = append(list, strconv.Quote(name))
	}
	return strings.Join(list, ", ")
}

// writeBricks copies the bricks in folders into the project, records their
// origin and commits both.
func (p project) writeBricks(ctx context.Context, folders map[string]string, lock map[string]installedBrick, message string) error {
	git, err := p.gitClean(ctx, bricksDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(p.path(bricksDir), 0o755); err != nil {
		return err
	}
	// Every copy is complete before the first folder changes.
	staged, err := os.MkdirTemp(p.path(bricksDir), ".new-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(staged) }()
	for key, folder := range folders {
		if err := copyBrick(folder, filepath.Join(staged, key)); err != nil {
			return err
		}
	}
	for key := range folders {
		target := p.path(bricksDir + "/" + key)
		if err := os.RemoveAll(target); err != nil {
			return err
		}
		if err := os.Rename(filepath.Join(staged, key), target); err != nil {
			return err
		}
	}
	content, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(p.path(bricksLock), append(content, '\n'), 0o644); err != nil {
		return err
	}
	// Outside the commit, so that the empty folder does not take part.
	_ = os.RemoveAll(staged)
	if git {
		p.commit(ctx, message, bricksDir)
	}
	return nil
}

func (p project) readLock() (map[string]installedBrick, error) {
	lock := map[string]installedBrick{}
	content, err := os.ReadFile(p.path(bricksLock))
	if errors.Is(err, fs.ErrNotExist) {
		return lock, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(content, &lock); err != nil {
		return nil, fmt.Errorf("%s: %w", bricksLock, err)
	}
	for key, entry := range lock {
		if !brickKey.MatchString(key) || !repositoryPath.MatchString(entry.Source) {
			return nil, fmt.Errorf("%s: the entry %q is invalid", bricksLock, key)
		}
	}
	return lock, nil
}

func (p project) hasBrick(key string) bool {
	info, err := os.Stat(p.path(bricksDir + "/" + key))
	return err == nil && info.IsDir() && brickKey.MatchString(key)
}

// fetch loads a repository: the named version, else the newest one, else the
// current state of a repository without versions. done removes it again.
func (p project) fetch(ctx context.Context, source, version string) (checkout, func(), error) {
	fail := func(err error) (checkout, func(), error) { return checkout{}, nil, err }
	url := repositoryURL(source)
	out, err := p.output(ctx, "git", "ls-remote", "--tags", "--refs", url)
	if err != nil {
		return fail(fmt.Errorf("%s cannot be read: %w\n%s", source, err, out))
	}
	tag := ""
	for _, line := range strings.Split(out, "\n") {
		_, name, ok := strings.Cut(line, "refs/tags/")
		if !ok {
			continue
		}
		if version != "" {
			if name == version {
				tag = name
			}
			continue
		}
		if _, ok := semver.Parse(name); !ok || strings.Contains(name, "-") {
			continue
		}
		// 2026.12.0 and its Go tag are the same version.
		if order := semver.Compare(semver.FromTag(name), semver.FromTag(tag)); tag == "" || order > 0 || order == 0 && !strings.HasPrefix(name, "v") {
			tag = name
		}
	}
	if version != "" && tag == "" {
		return fail(fmt.Errorf("%s has no version %s", source, version))
	}
	dir, err := os.MkdirTemp("", "tonkago-")
	if err != nil {
		return fail(err)
	}
	done := func() { _ = os.RemoveAll(dir) }
	args := []string{"-c", "core.autocrlf=false", "-c", "advice.detachedHead=false", "clone", "-q", "--depth", "1"}
	if tag != "" {
		args = append(args, "--branch", tag)
	}
	if out, err := p.output(ctx, "git", append(args, "--", url, dir)...); err != nil {
		done()
		return fail(fmt.Errorf("%s cannot be loaded: %w\n%s", source, err, out))
	}
	result := checkout{source: source, version: tag, dir: dir}
	if tag == "" {
		if result.version, err = p.output(ctx, "git", "-C", dir, "rev-parse", "HEAD"); err != nil {
			done()
			return fail(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		done()
		return fail(err)
	}
	for _, entry := range entries {
		if _, err := os.Stat(filepath.Join(dir, entry.Name(), "brick.json")); err == nil && entry.IsDir() && brickKey.MatchString(entry.Name()) {
			result.bricks = append(result.bricks, entry.Name())
		}
	}
	if len(result.bricks) == 0 {
		done()
		return fail(fmt.Errorf("%s contains no bricks", source))
	}
	// security.json names the version that closed the last hole of a brick.
	if content, err := os.ReadFile(filepath.Join(dir, "security.json")); err == nil {
		if err := json.Unmarshal(content, &result.security); err != nil {
			done()
			return fail(fmt.Errorf("%s: security.json: %w", source, err))
		}
	}
	return result, done, nil
}

// brickFiles calls visit for each file of a brick, in a fixed order.
func brickFiles(folder string, visit func(name string, content []byte) error) error {
	return filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path != folder && strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		name, err := filepath.Rel(folder, path)
		if err != nil {
			return err
		}
		// A link could lead to any file of this computer.
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%s in the brick %s is no regular file", name, filepath.Base(folder))
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return visit(filepath.ToSlash(name), content)
	})
}

// hashBrick identifies the content of a brick. Git may change the line ends
// of a project on Windows, so they do not count.
func hashBrick(folder string) (string, error) {
	hash := sha256.New()
	err := brickFiles(folder, func(name string, content []byte) error {
		content = bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))
		_, err := fmt.Fprintf(hash, "%s\n%d\n%s", name, len(content), content)
		return err
	})
	return "sha256:" + hex.EncodeToString(hash.Sum(nil)), err
}

func copyBrick(from, to string) error {
	return brickFiles(from, func(name string, content []byte) error {
		target := filepath.Join(to, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, content, 0o644)
	})
}

var templateField = regexp.MustCompile(`\.Editable\.[A-Za-z]+\s+"([^"]+)"`)

// lostFields names the fields of the old brick that the new one no longer has.
func lostFields(before, after string) ([]string, error) {
	old, err := brickFields(before)
	if err != nil {
		return nil, err
	}
	current, err := brickFields(after)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(old, func(name string) bool { return slices.Contains(current, name) }), nil
}

func brickFields(folder string) ([]string, error) {
	content, err := os.ReadFile(filepath.Join(folder, "brick.json"))
	if err != nil {
		return nil, err
	}
	var manifest struct {
		Settings []struct {
			Name string `json:"name"`
		} `json:"settings"`
	}
	if err := json.Unmarshal(content, &manifest); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(folder, "brick.json"), err)
	}
	var names []string
	for _, setting := range manifest.Settings {
		names = append(names, setting.Name)
	}
	template, err := os.ReadFile(filepath.Join(folder, "render.html"))
	if err != nil {
		return nil, err
	}
	for _, match := range templateField.FindAllSubmatch(template, -1) {
		names = append(names, string(match[1]))
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}
