package bundlehost

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/editables"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// Limits of one ApplyProjectFiles call.
const (
	projectFileMaxSize    = 256 << 10
	projectFileMaxChanges = 24
)

// projectFilePatterns is the complete allowlist of writable theme files
// (paths relative to the project). Everything else — Go code, config,
// emails, core, studio, bundle sources — is unreachable.
var projectFilePatterns = []*regexp.Regexp{
	regexp.MustCompile(`^templates/site/layout\.html$`),
	regexp.MustCompile(`^templates/site/documents/[a-z0-9][a-z0-9_-]{0,63}\.html$`),
	regexp.MustCompile(`^templates/site/assets/[a-z0-9][a-z0-9_-]{0,63}\.(css|js)$`),
	regexp.MustCompile(`^bricks/[a-z][a-z0-9_-]{0,63}/(brick\.json|render\.html|[a-z0-9][a-z0-9_-]{0,63}\.(css|js))$`),
}

// validProjectFilePath reports whether a path is a writable theme file.
func validProjectFilePath(path string) bool {
	for _, pattern := range projectFilePatterns {
		if pattern.MatchString(path) {
			return true
		}
	}
	return false
}

// projectFiles implements bundle.ProjectFilesHost on the theme and
// bricks directories of the running app.
type projectFiles struct {
	themesDir     string
	bricksDir     string
	renderOptions []render.Option
	// reload makes written files live (templates and bricks).
	reload func() error
	mu     sync.Mutex
}

func (p *projectFiles) root(path string) (dir, rel string, ok bool) {
	if p == nil || !validProjectFilePath(path) {
		return "", "", false
	}
	if rest, found := strings.CutPrefix(path, "templates/"); found && p.themesDir != "" {
		return p.themesDir, rest, true
	}
	if rest, found := strings.CutPrefix(path, "bricks/"); found && p.bricksDir != "" {
		return p.bricksDir, rest, true
	}
	return "", "", false
}

// abs maps a project path to its file and refuses symlinks that would
// lead out of the root directory.
func (p *projectFiles) abs(path string) (string, error) {
	dir, rel, ok := p.root(path)
	if !ok {
		return "", fmt.Errorf("%w: %s is not a theme file", core.ErrInvalid, path)
	}
	target := filepath.Join(dir, filepath.FromSlash(rel))
	rootReal, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", fmt.Errorf("theme directory: %w", err)
	}
	parent := filepath.Dir(target)
	for {
		if real, err := filepath.EvalSymlinks(parent); err == nil {
			if real != rootReal && !strings.HasPrefix(real, rootReal+string(filepath.Separator)) {
				return "", fmt.Errorf("%w: %s is outside the theme directory", core.ErrInvalid, path)
			}
			break
		}
		next := filepath.Dir(parent)
		if next == parent {
			break
		}
		parent = next
	}
	if info, err := os.Lstat(target); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return "", fmt.Errorf("%w: %s is a symbolic link", core.ErrInvalid, path)
	}
	return target, nil
}

// projectFilesAccess requires a real user with the theme permission:
// system access (bundle background work) never writes theme files.
func projectFilesAccess(access bundle.Access) error {
	if access.IsSystem() {
		return fmt.Errorf("%w: Theme files can only be changed on behalf of a user", core.ErrForbidden)
	}
	if !bundleaccess.Core(access).HasPermission(service.PermissionThemeFiles) {
		return fmt.Errorf("%w: Permission %q is missing", core.ErrForbidden, service.PermissionThemeFiles)
	}
	return nil
}

func (p *projectFiles) list() ([]bundle.ProjectFile, error) {
	var files []bundle.ProjectFile
	walk := func(dir, prefix string) error {
		if dir == "" {
			return nil
		}
		return filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if entry.Type()&fs.ModeSymlink != 0 || entry.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return nil
			}
			name := prefix + filepath.ToSlash(rel)
			if !validProjectFilePath(name) {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return nil
			}
			files = append(files, bundle.ProjectFile{Path: name, Size: info.Size(), Modified: info.ModTime()})
			return nil
		})
	}
	if err := walk(p.themesDir, "templates/"); err != nil {
		return nil, err
	}
	if err := walk(p.bricksDir, "bricks/"); err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}

func (p *projectFiles) read(path string) (string, bool, error) {
	target, err := p.abs(path)
	if err != nil {
		return "", false, err
	}
	raw, err := os.ReadFile(target)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return string(raw), true, nil
}

// apply checks all changes, writes them and reloads; nothing is written
// when a check fails.
func (p *projectFiles) apply(changes []bundle.ProjectFileChange) error {
	if p == nil {
		return fmt.Errorf("%w: Theme files are not available", core.ErrInvalid)
	}
	if len(changes) == 0 || len(changes) > projectFileMaxChanges {
		return fmt.Errorf("%w: 1 to %d files per change", core.ErrInvalid, projectFileMaxChanges)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	seen := map[string]bool{}
	targets := make([]string, len(changes))
	for i, change := range changes {
		if seen[change.Path] {
			return fmt.Errorf("%w: %s duplicated", core.ErrInvalid, change.Path)
		}
		seen[change.Path] = true
		target, err := p.abs(change.Path)
		if err != nil {
			return err
		}
		targets[i] = target
		if change.Delete {
			continue
		}
		if len(change.Content) > projectFileMaxSize || !utf8.ValidString(change.Content) || strings.ContainsRune(change.Content, 0) {
			return fmt.Errorf("%w: %s is too large or not text", core.ErrInvalid, change.Path)
		}
	}
	if err := p.checkTemplates(changes); err != nil {
		return err
	}
	if err := p.checkBricks(changes); err != nil {
		return err
	}
	before := make([]projectFileState, len(changes))
	for i, change := range changes {
		state, err := readProjectFileState(targets[i])
		if err != nil {
			return fmt.Errorf("%s: %w", change.Path, err)
		}
		before[i] = state
	}
	for i, change := range changes {
		if err := writeProjectFile(targets[i], change); err != nil {
			// The failed write may have left half a file.
			return errors.Join(fmt.Errorf("%s: %w", change.Path, err), restoreProjectFiles(targets[:i+1], changes, before))
		}
	}
	if p.reload != nil {
		if err := p.reload(); err != nil {
			err = errors.Join(fmt.Errorf("reload: %w", err), restoreProjectFiles(targets, changes, before))
			if again := p.reload(); again != nil {
				err = errors.Join(err, fmt.Errorf("reload after restore: %w", again))
			}
			return err
		}
	}
	return nil
}

// projectFileState is a theme file before a change set.
type projectFileState struct {
	exists  bool
	content []byte
	mode    fs.FileMode
}

func readProjectFileState(target string) (projectFileState, error) {
	info, err := os.Lstat(target)
	if errors.Is(err, fs.ErrNotExist) {
		return projectFileState{}, nil
	}
	if err != nil {
		return projectFileState{}, err
	}
	content, err := os.ReadFile(target)
	if err != nil {
		return projectFileState{}, err
	}
	return projectFileState{exists: true, content: content, mode: info.Mode().Perm()}, nil
}

// restoreProjectFiles takes a failed change set back, last file first.
// It continues after an error, so as much as possible is restored.
func restoreProjectFiles(targets []string, changes []bundle.ProjectFileChange, before []projectFileState) error {
	var failed error
	for i := len(targets) - 1; i >= 0; i-- {
		state := before[i]
		_, statErr := os.Lstat(targets[i])
		err := writeProjectFile(targets[i], bundle.ProjectFileChange{
			Path: changes[i].Path, Content: string(state.content), Delete: !state.exists,
		})
		if err == nil && state.exists && errors.Is(statErr, fs.ErrNotExist) {
			err = os.Chmod(targets[i], state.mode)
		}
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("restore %s: %w", changes[i].Path, err))
		}
	}
	return failed
}

func writeProjectFile(target string, change bundle.ProjectFileChange) error {
	if change.Delete {
		if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if strings.HasPrefix(change.Path, "bricks/") {
			// An emptied brick folder goes with its last file.
			_ = os.Remove(filepath.Dir(target))
		}
		return nil
	}
	// An existing file is rewritten in place: owner, mode and ACLs stay
	// (the theme usually belongs to the developer, not the app user).
	if info, err := os.Lstat(target); err == nil && info.Mode().IsRegular() {
		return os.WriteFile(target, []byte(change.Content), info.Mode().Perm())
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o775); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(target), ".tonkago-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	if _, err := temp.WriteString(change.Content); err != nil {
		_ = temp.Close()
		return err
	}
	// Group-writable, so a developer sharing the group (or an ACL) can
	// keep editing files the app created.
	if err := temp.Chmod(0o664); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), target)
}

// checkTemplates parses the changed templates together with the
// current theme (same functions as the live engine).
func (p *projectFiles) checkTemplates(changes []bundle.ProjectFileChange) error {
	overlay := ""
	for _, change := range changes {
		rel, isTemplate := strings.CutPrefix(change.Path, "templates/")
		if !isTemplate || change.Delete || !strings.HasSuffix(rel, ".html") {
			continue
		}
		if overlay == "" {
			dir, err := os.MkdirTemp("", "tonkago-theme-check-")
			if err != nil {
				return err
			}
			defer func() { _ = os.RemoveAll(dir) }()
			overlay = dir
		}
		target := filepath.Join(overlay, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, []byte(change.Content), 0o600); err != nil {
			return err
		}
	}
	if overlay == "" {
		return nil
	}
	var current fs.FS
	if p.themesDir != "" {
		if _, err := os.Stat(p.themesDir); err == nil {
			current = os.DirFS(p.themesDir)
		}
	}
	if _, err := render.LoadTemplateEngine(current, overlay, p.renderOptions...); err != nil {
		return fmt.Errorf("%w: Template error: %v", core.ErrInvalid, err)
	}
	return nil
}

// checkBricks loads every changed brick folder (current files plus the
// changes) and requires it to register under its folder key.
func (p *projectFiles) checkBricks(changes []bundle.ProjectFileChange) error {
	folders := map[string][]bundle.ProjectFileChange{}
	for _, change := range changes {
		rest, isBrick := strings.CutPrefix(change.Path, "bricks/")
		if !isBrick {
			continue
		}
		key, _, _ := strings.Cut(rest, "/")
		folders[key] = append(folders[key], change)
	}
	if len(folders) == 0 {
		return nil
	}
	dir, err := os.MkdirTemp("", "tonkago-brick-check-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	var keys []string
	for key, list := range folders {
		folder := filepath.Join(dir, key)
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return err
		}
		if entries, err := os.ReadDir(filepath.Join(p.bricksDir, key)); err == nil {
			for _, entry := range entries {
				if entry.Type().IsRegular() {
					if raw, err := os.ReadFile(filepath.Join(p.bricksDir, key, entry.Name())); err == nil {
						_ = os.WriteFile(filepath.Join(folder, entry.Name()), raw, 0o600)
					}
				}
			}
		}
		for _, change := range list {
			target := filepath.Join(folder, filepath.Base(change.Path))
			if change.Delete {
				_ = os.Remove(target)
				continue
			}
			if err := os.WriteFile(target, []byte(change.Content), 0o600); err != nil {
				return err
			}
		}
		if _, err := os.Stat(filepath.Join(folder, "brick.json")); err != nil {
			// The whole brick is being removed: nothing left to check.
			if remaining, _ := os.ReadDir(folder); len(remaining) > 0 {
				return fmt.Errorf("%w: Brick %s without brick.json", core.ErrInvalid, key)
			}
			_ = os.Remove(folder)
			continue
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return nil
	}
	registry, err := editables.LoadAreaBricks(dir)
	if err != nil {
		return fmt.Errorf("%w: Loading bricks: %v", core.ErrInvalid, err)
	}
	for _, key := range keys {
		if _, ok := registry.Type(key); !ok {
			return fmt.Errorf("%w: Brick %s is invalid (key in brick.json must be %q, at least one field; check field types, settings and render.html)", core.ErrInvalid, key, key)
		}
	}
	return nil
}

// bundle.ProjectFilesHost on the bundle host.

func (h *Host) ProjectFiles(_ context.Context, access bundle.Access) ([]bundle.ProjectFile, error) {
	if err := projectFilesAccess(access); err != nil {
		return nil, err
	}
	p, err := h.themeFiles(access, false)
	if err != nil {
		return nil, err
	}
	return p.list()
}

func (h *Host) ReadProjectFile(_ context.Context, access bundle.Access, path string) (string, bool, error) {
	if err := projectFilesAccess(access); err != nil {
		return "", false, err
	}
	p, err := h.themeFiles(access, false)
	if err != nil {
		return "", false, err
	}
	if p != h.projectFiles {
		if !strings.HasPrefix(path, "templates/") {
			return "", false, core.ErrForbidden
		}
		if _, err := os.Stat(p.themesDir); errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
	}
	return p.read(path)
}

func (h *Host) ApplyProjectFiles(ctx context.Context, access bundle.Access, changes []bundle.ProjectFileChange) (writeErr error) {
	ctx = h.writeContext(ctx, access, "ApplyProjectFiles")
	defer h.deniedWrite(ctx, &writeErr)
	if err := projectFilesAccess(access); err != nil {
		return err
	}
	p, err := h.themeFiles(access, true)
	if err != nil {
		return err
	}
	if p != h.projectFiles {
		h.projectFiles.mu.Lock()
		defer h.projectFiles.mu.Unlock()
	}
	if err := p.apply(changes); err != nil {
		return err
	}
	paths := make([]string, len(changes))
	for i, change := range changes {
		paths[i] = change.Path
		if change.Delete {
			paths[i] += " (deleted)"
		}
	}
	if len(changes) > 0 {
		h.securityWrite(ctx, "security.bundle_theme", map[string]any{"site_key": bundleaccess.ThemeSite(access), "file_count": len(changes), "files": paths[:min(20, len(paths))]})
	}
	slog.InfoContext(ctx, "theme files changed", "bundle", h.key, "user", access.UserID(), "site", bundleaccess.ThemeSite(access), "files", paths)
	return nil
}

var _ bundle.ProjectFilesHost = (*Host)(nil)

func (h *Host) ThemeAccess(ctx context.Context, a bundle.Access, id int64) (bundle.Access, string, error) {
	if err := projectFilesAccess(a); err != nil {
		return bundle.Access{}, "", err
	}
	if a.HasSite(service.PermissionThemeFiles, 0) {
		return a, "", nil
	}
	doc, err := h.GetDocument(ctx, a, id)
	if err != nil || doc == nil {
		return bundle.Access{}, "", core.ErrForbidden
	}
	user := bundleaccess.Core(a)
	if user.Sites == nil {
		return bundle.Access{}, "", core.ErrForbidden
	}
	root := user.Sites.Match(doc.Path)
	if root.ID == 0 || !a.HasSite(service.PermissionThemeFiles, root.ID) {
		return bundle.Access{}, "", core.ErrForbidden
	}
	return bundleaccess.WithThemeSite(a, root.Key), root.Key, nil
}

// Use the same logical paths as the shared theme, rooted under sites/<key>.
// Shared bricks never belong to a site override.
func (h *Host) themeFiles(a bundle.Access, write bool) (*projectFiles, error) {
	p := h.projectFiles
	if p == nil {
		return nil, core.ErrForbidden
	}
	key := bundleaccess.ThemeSite(a)
	if key == "" {
		if !a.HasSite(service.PermissionThemeFiles, 0) {
			return nil, core.ErrForbidden
		}
		return p, nil
	}
	if !a.HasSiteKey(service.PermissionThemeFiles, key) || !fs.ValidPath(key) || key == "." || strings.Contains(key, "/") || strings.ContainsRune(key, 92) || p.themesDir == "" {
		return nil, core.ErrForbidden
	}
	dir := p.themesDir
	for _, segment := range []string{"sites", key} {
		dir = filepath.Join(dir, segment)
		if write {
			if err := os.Mkdir(dir, 0755); err != nil && !errors.Is(err, fs.ErrExist) {
				return nil, err
			}
		}
		info, err := os.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) && !write {
			continue
		}
		if err != nil || !info.IsDir() {
			return nil, core.ErrForbidden
		}
	}
	return &projectFiles{themesDir: dir, renderOptions: p.renderOptions, reload: p.reload}, nil
}

// ReadThemeSource exposes default templates as read-only context. The
// proposal still records the actual override so undo restores inheritance.
func (h *Host) ReadThemeSource(ctx context.Context, a bundle.Access, path string) (string, bool, error) {
	text, exists, err := h.ReadProjectFile(ctx, a, path)
	if err != nil || exists || bundleaccess.ThemeSite(a) == "" {
		return text, exists, err
	}
	return h.projectFiles.read(path)
}
