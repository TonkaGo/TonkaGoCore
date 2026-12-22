package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// StudioStyle is one colour style of the Studio, for example the colours
// of a company. The Studio computes all shades from Accent; Light and
// Dark replace single values.
type StudioStyle struct {
	Key     string            `yaml:"key" json:"key"`
	Name    string            `yaml:"name" json:"name"`
	Accent  string            `yaml:"accent" json:"accent"`
	Neutral string            `yaml:"neutral" json:"neutral,omitempty"`
	Light   map[string]string `yaml:"light" json:"light,omitempty"`
	Dark    map[string]string `yaml:"dark" json:"dark,omitempty"`
}

// StudioStyles is the "studio" block of config/studio.yaml. The login
// page needs it, so it is public configuration without secrets.
type StudioStyles struct {
	Default     string        `yaml:"default" json:"default,omitempty"`
	HideBuiltin bool          `yaml:"hide_builtin" json:"hide_builtin,omitempty"`
	Styles      []StudioStyle `yaml:"styles" json:"styles,omitempty"`
	// Fixed reports that TONKAGO_STUDIO_STYLE sets the default.
	Fixed bool `yaml:"-" json:"-"`
}

// Selectable reports whether users can choose the style with this key.
func (s StudioStyles) Selectable(key string) bool {
	if slices.ContainsFunc(s.Styles, func(style StudioStyle) bool { return style.Key == key }) {
		return true
	}
	return !s.HideBuiltin && slices.Contains(builtinStudioStyles, key)
}

// StudioStyles returns the styles with the default that applies now:
// TONKAGO_STUDIO_STYLE, then the system setting, then config/studio.yaml.
// A stored style that no longer exists is ignored.
func (s *AppState) StudioStyles(ctx context.Context) StudioStyles {
	styles := s.Config.StudioStyles
	if styles.Fixed || s.Settings == nil {
		return styles
	}
	if key := s.Settings.ValueOf(ctx, settingStudioStyle); styles.Selectable(key) {
		styles.Default = key
	}
	return styles
}

const (
	settingStudioStyle = "studio.style"
	studioStylesFile   = "config/studio.yaml"
	maxStudioStyles    = 24
)

var (
	studioStyleKey   = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)
	studioStyleColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	// The styles of the Studio (src/studio/ui/studioStyles.ts).
	builtinStudioStyles = []string{"tonkago", "espresso", "slate", "forest", "berry", "graphite"}
	// The colour tokens of the Studio (src/styles/_variables.scss).
	studioColorTokens = []string{
		"bg", "surface", "surface-muted", "surface-alt", "border", "border-strong", "text", "text-muted",
		"primary", "primary-hover", "primary-soft", "on-primary", "focus",
		"danger", "danger-soft", "success", "success-soft", "warning", "warning-surface", "warning-border",
		"surface-inverse", "text-inverse", "row-hover", "row-selected", "cell-modified",
	}
)

// loadStudioStyles reads TONKAGO_STUDIO_CONFIG (default
// config/studio.yaml) and TONKAGO_STUDIO_STYLE. Only the default file may
// be missing.
func loadStudioStyles() (StudioStyles, error) {
	styles, err := loadStudioStylesFile()
	if err != nil {
		return StudioStyles{}, err
	}
	if key := strings.TrimSpace(os.Getenv("TONKAGO_STUDIO_STYLE")); key != "" {
		if !styles.Selectable(key) {
			return StudioStyles{}, fmt.Errorf("TONKAGO_STUDIO_STYLE: unknown style %q", key)
		}
		styles.Default, styles.Fixed = key, true
	}
	return styles, nil
}

func loadStudioStylesFile() (StudioStyles, error) {
	path := os.Getenv("TONKAGO_STUDIO_CONFIG")
	optional := path == ""
	if optional {
		path = studioStylesFile
	}
	file, err := os.Open(path)
	if optional && errors.Is(err, os.ErrNotExist) {
		return StudioStyles{}, nil
	}
	if err != nil {
		return StudioStyles{}, fmt.Errorf("read studio configuration: %w", err)
	}
	defer func() { _ = file.Close() }()
	styles, err := parseStudioStyles(file)
	if err != nil {
		return StudioStyles{}, fmt.Errorf("studio configuration %s: %w", path, err)
	}
	return styles, nil
}

func parseStudioStyles(source io.Reader) (StudioStyles, error) {
	var file struct {
		Studio StudioStyles `yaml:"studio"`
	}
	decoder := yaml.NewDecoder(source)
	decoder.KnownFields(true)
	if err := decoder.Decode(&file); err != nil {
		return StudioStyles{}, err
	}
	config := file.Studio
	if len(config.Styles) > maxStudioStyles {
		return StudioStyles{}, fmt.Errorf("more than %d styles", maxStudioStyles)
	}
	keys := []string{}
	for index := range config.Styles {
		style := &config.Styles[index]
		if err := style.validate(); err != nil {
			return StudioStyles{}, fmt.Errorf("style %q: %w", style.Key, err)
		}
		if slices.Contains(keys, style.Key) {
			return StudioStyles{}, fmt.Errorf("style %q is defined twice", style.Key)
		}
		keys = append(keys, style.Key)
	}
	if config.HideBuiltin && len(keys) == 0 {
		return StudioStyles{}, errors.New("hide_builtin needs at least one own style")
	}
	if config.Default != "" && !config.Selectable(config.Default) {
		return StudioStyles{}, fmt.Errorf("unknown default style %q", config.Default)
	}
	return config, nil
}

func (s *StudioStyle) validate() error {
	s.Name = strings.TrimSpace(s.Name)
	switch {
	case !studioStyleKey.MatchString(s.Key):
		return errors.New("the key needs lower-case letters, digits, - or _")
	case s.Name == "" || len([]rune(s.Name)) > 40:
		return errors.New("the name needs 1 to 40 characters")
	case !studioStyleColor.MatchString(s.Accent):
		return errors.New("accent needs a colour such as #2f6fbf")
	case s.Neutral != "" && !studioStyleColor.MatchString(s.Neutral):
		return errors.New("neutral needs a colour such as #6b7078")
	}
	for _, tokens := range []map[string]string{s.Light, s.Dark} {
		for name, value := range tokens {
			if !slices.Contains(studioColorTokens, name) {
				return fmt.Errorf("unknown colour %q", name)
			}
			if !studioStyleColor.MatchString(value) {
				return fmt.Errorf("%s needs a colour such as #2f6fbf", name)
			}
		}
	}
	return nil
}
