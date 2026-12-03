// Package patina exports the embedded filesystems so cmd/patina can hand
// them to the application packages (ARCHITECTURE_GO.md §3). go:embed cannot
// reach parent directories, hence this root package.
package patina

import (
	"embed"
	"fmt"
	"io/fs"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

//go:embed templates
var templatesFS embed.FS

// MigrationsFS holds the goose migration files.
var MigrationsFS = mustSub(migrationsFS, "migrations")

// TemplatesFS holds the built-in templates.
var TemplatesFS = mustSub(templatesFS, "templates")

// mustSub panics on invalid roots, which can only be a build-time mistake
// (panic during initialization is allowed, ARCHITECTURE_GO.md §19).
func mustSub(root embed.FS, dir string) fs.FS {
	sub, err := fs.Sub(root, dir)
	if err != nil {
		panic(fmt.Sprintf("embed %s: %v", dir, err))
	}
	return sub
}
