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

// Available compares the known versions with the running ones, so that an
// installed update disappears without a new look at the list.
func (u Updates) Available(ctx context.Context) ([]AvailableUpdate, error) {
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
	updates := []AvailableUpdate{}
	for _, part := range u.Installed {
		update := AvailableUpdate{Part: part.Key, Name: part.Name, Installed: part.Version}
		if version := released[part.Key]; newerVersion(part.Version, version) {
			update.Version = version
		}
		if version := fixed[part.Key]; newerVersion(part.Version, version) {
			update.Security = true
			if update.Version == "" || semver.Compare(update.Version, version) < 0 {
				update.Version = version
			}
		}
		if update.Version != "" {
			updates = append(updates, update)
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
