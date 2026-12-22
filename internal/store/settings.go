package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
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
			Domain:   row.Domain,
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
			Domain:   row.Domain,
			Key:      row.Key,
			Language: row.Language,
			Text:     row.Text,
		})
	}
	return translations, nil
}

// UpsertTranslation stores or replaces one text.
func (r *Settings) UpsertTranslation(ctx context.Context, translation Translation) error {
	var err error
	if translation.Domain == "studio" {
		if err2 := r.queries.EnsureStudioLanguage(ctx, translation.Language); err2 != nil {
			return mapError(err2)
		}
		err = r.queries.UpsertStudioTranslation(ctx, sqlc.UpsertStudioTranslationParams{
			Key: translation.Key, Language: translation.Language, Text: translation.Text,
		})
	} else {
		err = r.queries.UpsertTranslation(ctx, sqlc.UpsertTranslationParams{
			Domain: translation.Domain, Key: translation.Key,
			Language: translation.Language, Text: translation.Text,
		})
	}
	return translationError(err)
}

// DeleteTranslation removes every text of a key; ErrNotFound when the key
// does not exist.
func (r *Settings) DeleteTranslation(ctx context.Context, domain, key string) error {
	var affected int64
	var err error
	if domain == "studio" {
		affected, err = r.queries.DeleteStudioTranslation(ctx, key)
	} else {
		affected, err = r.queries.DeleteTranslation(ctx, sqlc.DeleteTranslationParams{Domain: domain, Key: key})
	}
	if err != nil {
		return mapError(err)
	}

	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// EnsureStudioLanguage registers a language code for the studio
// translation table; existing rows stay untouched.
func (r *Settings) EnsureStudioLanguage(ctx context.Context, code string) error {
	return mapError(r.queries.EnsureStudioLanguage(ctx, code))
}

// InsertMissingTranslation records a source text that the site requested.
func (r *Settings) InsertMissingTranslation(ctx context.Context, translation Translation) error {
	if translation.Domain == "studio" {
		if err := r.queries.EnsureStudioLanguage(ctx, translation.Language); err != nil {
			return mapError(err)
		}
		return mapError(r.queries.InsertMissingStudioTranslation(ctx, sqlc.InsertMissingStudioTranslationParams{
			Key: translation.Key, Language: translation.Language, Text: translation.Text,
		}))
	}
	return translationError(r.queries.InsertMissingTranslation(ctx, sqlc.InsertMissingTranslationParams{
		Domain: translation.Domain, Key: translation.Key, Language: translation.Language, Text: translation.Text,
	}))
}

// InstallTranslation adds or updates a catalog text and keeps edited ones
// unless overwrite is set.
func (r *Settings) InstallTranslation(ctx context.Context, translation Translation, overwrite bool) error {
	if translation.Domain == "studio" {
		return mapError(r.queries.InstallStudioTranslation(ctx, sqlc.InstallStudioTranslationParams{
			Key: translation.Key, Language: translation.Language, Text: translation.Text, Overwrite: overwrite,
		}))
	}
	return translationError(r.queries.InstallTranslation(ctx, sqlc.InstallTranslationParams{
		Domain: translation.Domain, Key: translation.Key, Language: translation.Language, Text: translation.Text, Overwrite: overwrite,
	}))
}

func translationError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return fmt.Errorf("%w: translation language does not exist", core.ErrInvalid)
	}
	return mapError(err)
}
