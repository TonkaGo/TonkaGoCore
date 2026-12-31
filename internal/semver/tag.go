package semver

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Go puts major versions above 1 into the import path. The Go tag of a release
// therefore carries year and month as its minor version: 2026.12.0 is
// v1.202612.0.
var (
	releaseTag  = regexp.MustCompile(`^v1\.(20\d{2})(\d{2})\.(.+)$`)
	releaseName = regexp.MustCompile(`^(20\d{2})\.(\d{1,2})\.(.+)$`)
)

// FromTag turns the Go tag of a release into its version. Older tags only lose
// the leading v.
func FromTag(tag string) string {
	match := releaseTag.FindStringSubmatch(tag)
	if match == nil {
		return strings.TrimPrefix(tag, "v")
	}
	return match[1] + "." + strings.TrimPrefix(match[2], "0") + "." + match[3]
}

// ToTag turns a version into its Go tag. Everything else stays as it is.
func ToTag(version string) string {
	match := releaseName.FindStringSubmatch(version)
	if match == nil {
		return version
	}
	month, _ := strconv.Atoi(match[2])
	return fmt.Sprintf("v1.%s%02d.%s", match[1], month, match[3])
}
