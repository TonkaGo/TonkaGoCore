package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// Language is a configured CMS language as used by services and the
// studio (ARCHITECTURE.md §5.2).
type Language = core.Language

// Languages provides language persistence.
type Languages struct {
	queries *sqlc.Queries
}

func NewLanguages(queries *sqlc.Queries) *Languages {
	return &Languages{queries: queries}
}

// List returns the languages with the default first.
func (r *Languages) List(ctx context.Context) ([]Language, error) {
	rows, err := r.queries.ListLanguages(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	return mapLanguages(rows), nil
}

func (r *Languages) DefaultLanguage(ctx context.Context) (string, error) {
	code, err := r.queries.GetDefaultLanguage(ctx)
	if err != nil {
		return "", mapError(err)
	}
	return code, nil
}

// ListActive returns only the active languages, default first.
func (r *Languages) ListActive(ctx context.Context) ([]Language, error) {
	all, err := r.List(ctx)
	if err != nil {
		return nil, err
	}
	active := make([]Language, 0, len(all))
	for _, language := range all {
		if language.Active {
			active = append(active, language)
		}
	}
	return active, nil
}

// Get returns nil when the language does not exist.
func (r *Languages) Get(ctx context.Context, code string) (*Language, error) {
	row, err := r.queries.GetLanguage(ctx, code)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapLanguage(row)
	return &mapped, nil
}

// Insert stores a new language; ConflictError on a duplicate code.
func (r *Languages) Insert(ctx context.Context, language Language) (Language, error) {
	fallbacks, err := encodeFallbacks(language.Fallbacks)
	if err != nil {
		return Language{}, err
	}
	row, err := r.queries.InsertLanguage(ctx, sqlc.InsertLanguageParams{
		Code:        language.Code,
		Name:        language.Name,
		IsDefault:   language.IsDefault,
		Active:      language.Active,
		Fallbacks:   fallbacks,
		IsMandatory: language.IsMandatory,
	})
	if err != nil {
		return Language{}, mapError(err)
	}
	return mapLanguage(row), nil
}

// Update replaces a language row; ErrNotFound when it does not exist.
func (r *Languages) Update(ctx context.Context, language Language) (Language, error) {
	fallbacks, err := encodeFallbacks(language.Fallbacks)
	if err != nil {
		return Language{}, err
	}
	row, err := r.queries.UpdateLanguage(ctx, sqlc.UpdateLanguageParams{
		Code:        language.Code,
		Name:        language.Name,
		IsDefault:   language.IsDefault,
		Active:      language.Active,
		Fallbacks:   fallbacks,
		IsMandatory: language.IsMandatory,
	})
	if err != nil {
		return Language{}, mapError(err)
	}
	return mapLanguage(row), nil
}

// ClearDefault removes the default flag from every other language.
func (r *Languages) ClearDefault(ctx context.Context, keepCode string) error {
	return mapError(r.queries.ClearDefaultLanguage(ctx, keepCode))
}

// Delete removes a language; ErrNotFound when it does not exist.
func (r *Languages) Delete(ctx context.Context, code string) error {
	affected, err := r.queries.DeleteLanguage(ctx, code)
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

func mapLanguages(rows []sqlc.Language) []Language {
	languages := make([]Language, 0, len(rows))
	for _, row := range rows {
		languages = append(languages, mapLanguage(row))
	}
	return languages
}

func mapLanguage(row sqlc.Language) Language {
	return Language{
		Code:        row.Code,
		Name:        row.Name,
		IsDefault:   row.IsDefault,
		Active:      row.Active,
		Fallbacks:   decodeFallbacks(row.Fallbacks),
		IsMandatory: row.IsMandatory,
	}
}

// encodeFallbacks marshals the ordered fallback list for the jsonb
// column (empty list stores as []).
func encodeFallbacks(fallbacks []string) ([]byte, error) {
	if fallbacks == nil {
		fallbacks = []string{}
	}
	encoded, err := json.Marshal(fallbacks)
	if err != nil {
		return nil, mapError(fmt.Errorf("encode language fallbacks: %w", err))
	}
	return encoded, nil
}

// decodeFallbacks parses the jsonb column; broken values degrade to an
// empty list.
func decodeFallbacks(raw []byte) []string {
	var fallbacks []string
	if len(raw) == 0 || json.Unmarshal(raw, &fallbacks) != nil {
		return []string{}
	}
	if fallbacks == nil {
		return []string{}
	}
	return fallbacks
}
