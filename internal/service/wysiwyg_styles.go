package service

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type WysiwygStyle struct {
	Label string `json:"label"`
	Tag   string `json:"tag"`
	Class string `json:"class"`
}

type wysiwygStylesFile struct {
	Styles []WysiwygStyle `json:"styles"`
}

var wysiwygStyleClassPattern = regexp.MustCompile(`^tonkago-rte-[a-z0-9]+(?:[a-z0-9_-]*[a-z0-9])?$`)

func LoadWysiwygStyles(themesDir string) ([]WysiwygStyle, error) {
	path := filepath.Join(themesDir, "site", "wysiwyg-styles.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []WysiwygStyle{}, nil
		}
		return nil, fmt.Errorf("read wysiwyg styles: %w", err)
	}

	var file wysiwygStylesFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("parse wysiwyg styles: %w", err)
	}
	if len(file.Styles) > 100 {
		return nil, fmt.Errorf("parse wysiwyg styles: at most 100 styles are allowed")
	}

	seen := make(map[string]struct{}, len(file.Styles))
	for i := range file.Styles {
		style := &file.Styles[i]
		style.Label = strings.TrimSpace(style.Label)
		style.Tag = strings.ToLower(strings.TrimSpace(style.Tag))
		style.Class = strings.TrimSpace(style.Class)
		if style.Label == "" || len(style.Label) > 80 {
			return nil, fmt.Errorf("parse wysiwyg styles: style %d has an invalid label", i+1)
		}
		switch style.Tag {
		case "p", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "pre":
		default:
			return nil, fmt.Errorf("parse wysiwyg styles: style %q has an unsupported tag %q", style.Label, style.Tag)
		}
		if !wysiwygStyleClassPattern.MatchString(style.Class) {
			return nil, fmt.Errorf("parse wysiwyg styles: style %q class must start with tonkago-rte- and contain only CSS-safe characters", style.Label)
		}
		key := style.Tag + "\x00" + style.Class
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("parse wysiwyg styles: duplicate tag/class pair for %q", style.Label)
		}
		seen[key] = struct{}{}
	}
	if file.Styles == nil {
		return []WysiwygStyle{}, nil
	}
	return file.Styles, nil
}
