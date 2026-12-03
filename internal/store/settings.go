package store

import (
	"context"
	"encoding/json"

	"github.com/patina-cms/patina/internal/core"
	"github.com/patina-cms/patina/internal/store/sqlc"
)

// Setting is one system setting as used by services and the studio.
type Setting = core.Setting

// Translation is one shared translation text (key + language).
type Translation = core.Translation

// Settings provides system settings and translation persistence.
type Settings struct {
	queries *sqlc.Queries
}

func NewSettings(queries *sqlc.Queries) *Settings {
	return &Settings{queries: queries}
}

// List returns every setting ordered by key.
func (r *Settings) List(ctx context.Context) ([]Setting, error) {
	rows, err := r.queries.ListSettings(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	settings := make([]Setting, 0, len(rows))
	for _, row := range rows {
		settings = append(settings, Setting{Key: row.Key, Value: row.Value})
	}
	return settings, nil
}

// Upsert stores a setting value (raw JSON).
func (r *Settings) Upsert(ctx context.Context, key string, value json.RawMessage) error {
	return mapError(r.queries.UpsertSetting(ctx, sqlc.UpsertSettingParams{
		Key:   key,
		Value: value,
	}))
}

// Translations returns every translation ordered by key and language.
func (r *Settings) Translations(ctx context.Context) ([]Translation, error) {
	rows, err := r.queries.ListTranslations(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	translations := make([]Translation, 0, len(rows))
	for _, row := range rows {
		translations = append(translations, Translation{
			Key:      row.Key,
			Language: row.Language,
			Text:     row.Text,
		})
	}
	return translations, nil
}

// TranslationsByLanguage returns the texts of one language.
func (r *Settings) TranslationsByLanguage(ctx context.Context, language string) ([]Translation, error) {
	rows, err := r.queries.ListTranslationsByLanguage(ctx, language)
	if err != nil {
		return nil, mapError(err)
	}
	translations := make([]Translation, 0, len(rows))
	for _, row := range rows {
		translations = append(translations, Translation{
			Key:      row.Key,
			Language: row.Language,
			Text:     row.Text,
		})
	}
	return translations, nil
}

// UpsertTranslation stores or replaces one text.
func (r *Settings) UpsertTranslation(ctx context.Context, translation Translation) error {
	return mapError(r.queries.UpsertTranslation(ctx, sqlc.UpsertTranslationParams{
		Key:      translation.Key,
		Language: translation.Language,
		Text:     translation.Text,
	}))
}

// DeleteTranslation removes every text of a key; ErrNotFound when the key
// does not exist.
func (r *Settings) DeleteTranslation(ctx context.Context, key string) error {
	affected, err := r.queries.DeleteTranslation(ctx, key)
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}
