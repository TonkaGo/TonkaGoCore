package tonkago

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The version of the binary, the newest changelog entry and the Helm chart
// belong together. A beta has no image, so the chart keeps the last release.
func TestVersionMatchesReleaseFiles(t *testing.T) {
	for file, pattern := range map[string]string{
		"CHANGELOG.md":                   `(?m)^## (\d\S+)`,
		"deploy/helm/tonkago/Chart.yaml": `(?m)^appVersion: "([^"]+)"`,
	} {
		if strings.HasSuffix(version, "-beta") && strings.HasSuffix(file, "Chart.yaml") {
			continue
		}
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		match := regexp.MustCompile(pattern).FindSubmatch(content)
		if match == nil || string(match[1]) != version {
			t.Errorf("%s names %q, the binary %q", file, match, version)
		}
	}
}
