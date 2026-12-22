package tonkago

// Shipped translation catalogs (ARCHITECTURE.md §5.2): the studio UI
// texts as CSV in the import dialect, embedded like MigrationsFS and
// installed via translations install. Missing keys are added only; overwriting stays
// an explicit API action.

import (
	"fmt"
	studio "github.com/TonkaGo/TonkaGoStudio/translations"
	"io/fs"
	"os"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

var translationCatalogFS = studio.Catalogs

// StudioCatalogs parses the embedded studio translation catalogs.
func StudioCatalogs() ([]core.Translation, error) {
	entries, err := fs.Glob(translationCatalogFS, "studio-*.csv")
	if err != nil {
		return nil, fmt.Errorf("listing translation catalogs: %w", err)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("no translation catalogs embedded")
	}
	rows := make([]core.Translation, 0, 1024)
	for _, entry := range entries {
		data, err := translationCatalogFS.ReadFile(entry)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", entry, err)
		}
		parsed, skipped, err := service.ParseTranslationCSVLax(data)
		if err != nil {
			return nil, fmt.Errorf("parsing %s: %w", entry, err)
		}
		if skipped > 0 {
			fmt.Fprintf(os.Stderr, "warning: %s: skipped %d malformed rows\n", entry, skipped)
		}
		rows = append(rows, parsed...)
	}
	return rows, nil
}
