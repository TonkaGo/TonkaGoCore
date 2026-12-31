package service

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/semver"
)

// ReleasedVersionsURL lists the newest version of each part.
const ReleasedVersionsURL = "https://docs.tonkago.com/releases.json"

// InstalledPart is the core, the studio or a bundle of this server.
type InstalledPart struct{ Key, Name, Version string }

// AvailableUpdate is a newer version of an installed part.
type AvailableUpdate struct {
	Part      string `json:"part"`
	Name      string `json:"name"`
	Installed string `json:"installed"`
	Version   string `json:"version"`
	// Security marks a version that closes a known security hole.
	Security bool `json:"security"`
}

// Updates tells which installed parts have a newer version. Like
// SecurityNotices it takes only plain version numbers from the public list.
type Updates struct {
	URL       string
	Client    *http.Client
	Installed []InstalledPart
	// Released and Remember keep the newest version of the installed parts.
	Released func(ctx context.Context) (map[string]string, error)
	Remember func(ctx context.Context, released map[string]string) error
	// Announced returns the open security updates, see SecurityNotices.
	Announced func(ctx context.Context) ([]string, error)
}

// Refresh reads the public list. A failure keeps the last known versions.
func (u Updates) Refresh(ctx context.Context) error {
	released, err := readVersions(ctx, u.Client, u.URL)
	if err != nil {
		return fmt.Errorf("released versions: %w", err)
	}
	maps.DeleteFunc(released, func(part, version string) bool {
		for _, installed := range u.Installed {
			if installed.Key == part {
				return !releasedVersion.MatchString(version)
			}
		}
		return true
	})
	return u.Remember(ctx, released)
}

// The states of an installed part.
const (
	PartCurrent  = "current"
	PartOutdated = "update"
	PartInsecure = "security"
	// PartUnknown is a part that the public list does not name, for example a
	// bundle of the project, or one without a version number.
	PartUnknown = "unknown"
)

// PartVersion is an installed part with the newer version, if there is one.
type PartVersion struct {
	Part      string `json:"part"`
	Name      string `json:"name"`
	Installed string `json:"installed"`
	Status    string `json:"status"`
	Version   string `json:"version,omitempty"`
}

// PartVersions compares the installed parts with the released versions and
// with the announced security updates.
func PartVersions(installed []InstalledPart, released, fixed map[string]string) []PartVersion {
	parts := make([]PartVersion, 0, len(installed))
	for _, part := range installed {
		entry := PartVersion{Part: part.Key, Name: part.Name, Installed: part.Version, Status: PartUnknown}
		if _, numbered := semver.Parse(part.Version); numbered && releasedVersion.MatchString(released[part.Key]) {
			entry.Status = PartCurrent
		}
		if version := released[part.Key]; newerVersion(part.Version, version) {
			entry.Status, entry.Version = PartOutdated, version
		}
		if version := fixed[part.Key]; newerVersion(part.Version, version) {
			entry.Status = PartInsecure
			if entry.Version == "" || semver.Compare(entry.Version, version) < 0 {
				entry.Version = version
			}
		}
		parts = append(parts, entry)
	}
	return parts
}

// Versions compares the known versions with the running ones, so that an
// installed update disappears without a new look at the list.
func (u Updates) Versions(ctx context.Context) ([]PartVersion, error) {
	released, err := u.Released(ctx)
	if err != nil {
		return nil, fmt.Errorf("known versions: %w", err)
	}
	announced, err := u.Announced(ctx)
	if err != nil {
		return nil, fmt.Errorf("announced security updates: %w", err)
	}
	fixed := make(map[string]string, len(announced))
	for _, entry := range announced {
		part, version, _ := strings.Cut(entry, " ")
		fixed[part] = version
	}
	return PartVersions(u.Installed, released, fixed), nil
}

// Available lists only the parts with a newer version.
func (u Updates) Available(ctx context.Context) ([]AvailableUpdate, error) {
	parts, err := u.Versions(ctx)
	if err != nil {
		return nil, err
	}
	updates := []AvailableUpdate{}
	for _, part := range parts {
		if part.Version != "" {
			updates = append(updates, AvailableUpdate{Part: part.Part, Name: part.Name, Installed: part.Installed, Version: part.Version, Security: part.Status == PartInsecure})
		}
	}
	return updates, nil
}

// newerVersion accepts only plain version numbers from outside. An installed
// version without a number, such as a development build, is never outdated.
func newerVersion(installed, version string) bool {
	_, known := semver.Parse(installed)
	return known && releasedVersion.MatchString(version) && semver.Compare(installed, version) < 0
}
