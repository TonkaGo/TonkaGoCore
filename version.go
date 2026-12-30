package tonkago

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/semver"
)

// developmentVersion matches a module version between two tags.
var developmentVersion = regexp.MustCompile(`\d{14}-[0-9a-f]{12}$`)

// studioTexts is the module that brings the texts of the studio.
const studioTexts = "github.com/TonkaGo/TonkaGoStudio/translations"

// studioBuild is what the studio build writes to <distDir>/version.json.
type studioBuild struct {
	Version string `json:"version"`
	MinCore string `json:"min_core"`
}

// installedStudio reads the installed studio. It is empty when the file is
// missing or unreadable: an older studio does not write it, and the version
// checks then skip it.
func installedStudio(distDir string) studioBuild {
	if distDir == "" {
		return studioBuild{}
	}
	raw, err := os.ReadFile(filepath.Join(distDir, "version.json"))
	if err != nil {
		return studioBuild{}
	}
	var build studioBuild
	if json.Unmarshal(raw, &build) != nil {
		return studioBuild{}
	}
	build.Version = strings.TrimSpace(build.Version)
	return build
}

// notice returns a warning when the core is older than the studio needs.
func (s studioBuild) notice(coreVersion string) string {
	if semver.AtLeast(coreVersion, s.MinCore) {
		return ""
	}
	return fmt.Sprintf("Studio %s needs core %s (installed %s)", s.Version, s.MinCore, coreVersion)
}

// releaseTag matches the Go tag of a release. Go puts major versions above 1
// into the import path, so year and month form the minor version.
var releaseTag = regexp.MustCompile(`^v1\.(20\d{2})(\d{2})\.(.+)$`)

// releaseVersion turns the Go tag of a release into its version:
// v1.202612.0 is 2026.12.0. Older tags only lose the leading v.
func releaseVersion(tag string) string {
	match := releaseTag.FindStringSubmatch(tag)
	if match == nil {
		return strings.TrimPrefix(tag, "v")
	}
	return match[1] + "." + strings.TrimPrefix(match[2], "0") + "." + match[3]
}

// studioTextsVersion is the version of the studio texts in this program.
func studioTextsVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, module := range info.Deps {
		if module.Path == studioTexts {
			return releaseVersion(module.Version)
		}
	}
	return ""
}

// bundleVersionNotice returns a warning when the installed core or
// studio is older than the bundle declared it needs, else "". The
// checks fail open (semver.AtLeast): a bundle without a requirement, or
// an unknown installed version, never produces a notice.
func bundleVersionNotice(manifest BundleManifest, coreVersion, studioVer string) string {
	var parts []string
	if !semver.AtLeast(coreVersion, manifest.MinCore) {
		parts = append(parts, fmt.Sprintf("needs core %s (installed %s)", manifest.MinCore, coreVersion))
	}
	if studioVer != "" && !semver.AtLeast(studioVer, manifest.MinStudio) {
		parts = append(parts, fmt.Sprintf("needs studio %s (installed %s)", manifest.MinStudio, studioVer))
	}
	if len(parts) == 0 {
		return ""
	}
	return manifest.Name + " " + strings.Join(parts, "; ")
}

// checkVersions prints the installed versions and fails when they do not
// belong together. It needs neither database nor configuration, so an upgrade
// can run it on the new image before it touches the site.
func checkVersions(stdout io.Writer, distDir, texts string, bundles []Bundle) error {
	studio := installedStudio(distDir)
	_, _ = fmt.Fprintf(stdout, "core %s\n", version)
	if studio.Version != "" {
		_, _ = fmt.Fprintf(stdout, "studio %s\n", studio.Version)
	}
	var problems []error
	report := func(notice string) {
		if notice != "" {
			problems = append(problems, errors.New(notice))
		}
	}
	report(studio.notice(version))
	if studio.Version != "" && texts != "" && !developmentVersion.MatchString(texts) && semver.Compare(studio.Version, texts) != 0 {
		report(fmt.Sprintf("Studio %s needs its texts in the same version (installed %s)", studio.Version, texts))
	}
	for _, bundle := range bundles {
		manifest := bundle.Manifest()
		_, _ = fmt.Fprintf(stdout, "%s %s\n", manifest.Key, manifest.Version)
		report(bundleVersionNotice(manifest, version, studio.Version))
	}
	return errors.Join(problems...)
}
