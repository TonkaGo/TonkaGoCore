package service

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
)

func brickTranslationKey(parts ...string) string {
	escaped := make([]string, len(parts))
	for i, part := range parts {
		escaped[i] = strings.ReplaceAll(url.QueryEscape(part), ".", "%2E")
	}
	return strings.Join(escaped, ".")
}

func brickTranslationTexts(brick core.BrickType) (map[string]string, error) {
	texts := make(map[string]string)
	add := func(text string, parts ...string) error {
		if strings.TrimSpace(text) == "" {
			return nil
		}
		key := brickTranslationKey(parts...)
		if len(key) > 1024 || strings.ContainsRune(key, 0) {
			return fmt.Errorf("invalid brick translation key %q", key)
		}
		if _, exists := texts[key]; exists {
			return fmt.Errorf("duplicate brick translation key %q", key)
		}
		texts[key] = text
		return nil
	}
	if err := add(brick.Label, "brick", brick.Key, "label"); err != nil {
		return nil, err
	}
	if err := add(brick.Description, "brick", brick.Key, "description"); err != nil {
		return nil, err
	}
	for _, group := range []struct {
		name   string
		fields []core.BrickField
	}{{"fields", brick.Fields}, {"settings", brick.Settings}} {
		for _, field := range group.fields {
			if err := add(field.Label, "brick", brick.Key, group.name, field.Name, "label"); err != nil {
				return nil, err
			}
			for _, option := range field.Options {
				if err := add(option.Label, "brick", brick.Key, group.name, field.Name, "options", option.Value, "label"); err != nil {
					return nil, err
				}
			}
		}
	}
	return texts, nil
}

// BrickTranslationRows returns the catalog rows (studio domain, English)
// of the brick manifest texts.
func BrickTranslationRows(bricks []core.BrickType) ([]core.Translation, error) {
	rows := make([]core.Translation, 0, len(bricks)*4)
	for _, brick := range bricks {
		texts, err := brickTranslationTexts(brick)
		if err != nil {
			return nil, err
		}
		for key, text := range texts {
			rows = append(rows, core.Translation{
				Domain: "studio", Key: key, Language: "en", Text: text,
			})
		}
	}
	return rows, nil
}

// LocalizeBricks returns independent copies with translated manifest labels.
// LocalizeBricks resolves the brick texts for one studio language:
// an edited translation row wins, then the manifest's own translation
// for the language (or its base language, de-CH → de), then the
// manifest's English base text.
func LocalizeBricks(bricks []core.BrickType, rows []core.Translation, language string) []core.BrickType {
	language = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(language), "_", "-"))
	baseLanguage, _, _ := strings.Cut(language, "-")
	messages := make(map[string]string)
	for _, row := range rows {
		if row.Domain == "studio" && row.Text != "" {
			messages[row.Key] = row.Text
		}
	}
	result := make([]core.BrickType, len(bricks))
	for i, brick := range bricks {
		own := brick.Translations[language]
		if own == nil {
			own = brick.Translations[baseLanguage]
		}
		translated := func(fallback string, parts ...string) string {
			if text := messages[brickTranslationKey(parts...)]; text != "" {
				return text
			}
			// parts = brick, <key>, <relative key parts…>
			if len(parts) > 2 {
				if text := own[strings.Join(parts[2:], ".")]; text != "" {
					return text
				}
			}
			return fallback
		}
		result[i] = brick
		result[i].Label = translated(brick.Label, "brick", brick.Key, "label")
		result[i].Description = translated(brick.Description, "brick", brick.Key, "description")
		localizeFields := func(group string, fields []core.BrickField) []core.BrickField {
			if fields == nil {
				return nil
			}
			copyFields := append([]core.BrickField{}, fields...)
			for j, field := range copyFields {
				copyFields[j].Label = translated(field.Label, "brick", brick.Key, group, field.Name, "label")
				if field.Options != nil {
					copyFields[j].Options = append([]core.BrickOption{}, field.Options...)
					for k, option := range field.Options {
						copyFields[j].Options[k].Label = translated(option.Label, "brick", brick.Key, group, field.Name, "options", option.Value, "label")
					}
				}
			}
			return copyFields
		}
		result[i].Fields = localizeFields("fields", brick.Fields)
		result[i].Settings = localizeFields("settings", brick.Settings)
	}
	return result
}
