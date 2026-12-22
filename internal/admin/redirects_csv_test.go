package admin

import (
	"slices"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestRedirectImportReversesTheProtection(t *testing.T) {
	record := make([]string, len(redirectCSVHeader))
	record[2], record[3], record[4] = core.CSVText("/a;=1+1"), core.CSVText("@b"), "301"
	if !slices.Equal(record[2:4], []string{"/a;'=1+1", "'@b"}) {
		t.Fatalf("export = %q", record[2:4])
	}
	body, _, err := redirectFromCSV(record)
	if err != nil || body.Source != "/a;=1+1" || body.Target != "@b" {
		t.Fatalf("import = %+v, %v", body, err)
	}
}
