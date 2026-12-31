package service

import (
	"crypto/rand"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

// InstallFrontend copies the Vite build of the project into the static dir.
// The manifest changes last, so that pages never name a file that is missing.
// Files of older builds stay for pages that are still in a cache.
func (c Config) InstallFrontend() error {
	if c.FrontendDistDir == "" {
		return nil
	}
	source := os.DirFS(c.FrontendDistDir)
	const manifest = ".vite/manifest.json"
	if info, err := fs.Stat(source, manifest); err != nil || info.Size() == 0 {
		return fmt.Errorf("no frontend build in %s: run the build in the folder frontend first", c.FrontendDistDir)
	}
	// Root keeps every write inside the static dir, also through links.
	static, err := os.OpenRoot(c.StaticDir())
	if err != nil {
		return err
	}
	defer func() { _ = static.Close() }()
	err = fs.WalkDir(source, ".", func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case name == ".":
			return nil
		case strings.HasPrefix(name, "."):
			// Files of the build tool are not public.
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		case entry.IsDir():
			return static.MkdirAll(name, 0o755)
		case !entry.Type().IsRegular():
			return fmt.Errorf("%s is no regular file", name)
		}
		return installFile(source, name, static, name)
	})
	if err != nil {
		return err
	}
	return installFile(source, manifest, static, "manifest.json")
}

// installFile replaces the target in one step.
func installFile(source fs.FS, name string, root *os.Root, target string) error {
	in, err := source.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	temporary := path.Join(path.Dir(target), ".install-"+rand.Text())
	out, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if e := out.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = root.Rename(temporary, target)
	}
	if err != nil {
		_ = root.Remove(temporary)
	}
	return err
}
