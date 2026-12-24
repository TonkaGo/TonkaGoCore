package store

// Website settings persistence (typed, site-scoped editor values).

import (
	"context"
	"errors"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// WebsiteSetting is one typed, site-scoped editor value.
type WebsiteSetting = sqlc.WebsiteSetting

// WebsiteSettings provides the persistence.
type WebsiteSettings struct {
	queries *sqlc.Queries
}

func NewWebsiteSettings(queries *sqlc.Queries) *WebsiteSettings {
	return &WebsiteSettings{queries: queries}
}

// Create adds a setting; siteID nil = global scope.
func (w *WebsiteSettings) Create(ctx context.Context, siteID *int64, name, settingType, language, value string) (*WebsiteSetting, error) {
	created, err := w.queries.CreateWebsiteSetting(ctx, sqlc.CreateWebsiteSettingParams{
		SiteID:   siteID,
		Name:     name,
		Type:     settingType,
		Language: languagePtr(language),
		Value:    value,
	})
	if errors.Is(mapError(err), core.ErrNotFound) {
		return nil, core.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &created, nil
}

// Update changes a setting row; ErrNotFound when missing.
func (w *WebsiteSettings) Update(ctx context.Context, id int64, siteID *int64, name, settingType, language, value string) (*WebsiteSetting, error) {
	updated, err := w.queries.UpdateWebsiteSetting(ctx, sqlc.UpdateWebsiteSettingParams{
		ID:       id,
		SiteID:   siteID,
		Name:     name,
		Type:     settingType,
		Language: languagePtr(language),
		Value:    value,
	})
	if errors.Is(mapError(err), core.ErrNotFound) {
		return nil, core.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// Delete removes a setting; unknown IDs stay silent.
func (w *WebsiteSettings) Delete(ctx context.Context, id int64) error {
	return w.queries.DeleteWebsiteSetting(ctx, id)
}

// List returns the settings of a site merged with the global ones
// (site rows win by name); siteID nil lists only global rows.
func (w *WebsiteSettings) List(ctx context.Context, siteID *int64) ([]WebsiteSetting, error) {
	return w.queries.ListWebsiteSettings(ctx, siteID)
}

// FindExact returns the row with exactly this site, name and language
// (no global fallback); nil when none exists.
func (w *WebsiteSettings) FindExact(ctx context.Context, siteID *int64, name, language string) (*WebsiteSetting, error) {
	row, err := w.queries.FindWebsiteSettingExact(ctx, sqlc.FindWebsiteSettingExactParams{
		SiteID:   siteID,
		Name:     name,
		Language: language,
	})
	if errors.Is(mapError(err), core.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// Find resolves one value with the site-over-global precedence.
func (w *WebsiteSettings) Find(ctx context.Context, siteID *int64, name, language string) (*WebsiteSetting, error) {
	row, err := w.queries.FindWebsiteSetting(ctx, sqlc.FindWebsiteSettingParams{
		SiteID:   siteID,
		Name:     name,
		Language: languagePtr(language),
	})
	if errors.Is(mapError(err), core.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// languagePtr normalizes an optional language code for pgx.
func languagePtr(language string) *string {
	if language == "" {
		return nil
	}
	return &language
}
