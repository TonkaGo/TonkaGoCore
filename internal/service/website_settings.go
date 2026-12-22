package service

// Website settings (editor-style, site-scoped): typed values that
// templates, controllers, bundles and the core read server-side.
// There is no public endpoint — the admin API needs settings.manage,
// so nothing leaks into JS or anonymous responses; templates reach
// values only through the render view (.Doc.Website / .Doc.WebsiteURL).

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// WebsiteSettingTypes lists the editable value types.
// "document", "asset" and "object" hold the id of the linked element.
var WebsiteSettingTypes = map[string]bool{"text": true, "document": true, "asset": true, "object": true}

// WebsiteSettingsService reads and writes website settings.
type WebsiteSettingsService struct {
	store *store.WebsiteSettings
	// languageActive reports whether a language code is installed and active.
	// Set after construction (SetLanguageCheck); without it no language check runs.
	languageActive func(ctx context.Context, code string) (bool, error)
}

func NewWebsiteSettingsService(websiteSettings *store.WebsiteSettings) *WebsiteSettingsService {
	return &WebsiteSettingsService{store: websiteSettings}
}

// SetLanguageCheck wires the check that a setting's language is installed.
func (s *WebsiteSettingsService) SetLanguageCheck(check func(ctx context.Context, code string) (bool, error)) {
	s.languageActive = check
}

// List returns the settings visible for a site: the site's rows and
// the global ones (site_id nil marks global rows).
func (s *WebsiteSettingsService) List(ctx context.Context, access core.UserAccess, siteID *int64) ([]store.WebsiteSetting, error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return nil, core.ErrForbidden
	}
	return s.store.List(ctx, siteID)
}

// ValueOf resolves one value with the site-over-global precedence
// ("" when unset). This is the server-side read for templates,
// controllers and bundles.
func (s *WebsiteSettingsService) ValueOf(ctx context.Context, siteID *int64, name string) (string, error) {
	row, err := s.store.Find(ctx, siteID, name, "")
	if err != nil {
		return "", err
	}
	if row == nil {
		return "", nil
	}
	return row.Value, nil
}

// DocumentIDOf resolves a document-type setting to the document id
// (false when unset or not numeric).
func (s *WebsiteSettingsService) DocumentIDOf(ctx context.Context, siteID *int64, name string) (int64, bool, error) {
	value, err := s.ValueOf(ctx, siteID, name)
	if err != nil || value == "" {
		return 0, false, err
	}
	id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || id <= 0 {
		return 0, false, nil
	}
	return id, true, nil
}

// FindForRender resolves one setting row for a page render (the
// view turns it into text or a document URL). No rights needed —
// the public render path is the read surface, never an API.
func (s *WebsiteSettingsService) FindForRender(ctx context.Context, siteID *int64, name string) (*store.WebsiteSetting, error) {
	return s.store.Find(ctx, siteID, name, "")
}

// Set creates or updates one setting (settings.manage).
func (s *WebsiteSettingsService) Set(ctx context.Context, access core.UserAccess, id int64, siteID *int64, name, settingType, language, value string) (*store.WebsiteSetting, error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return nil, core.ErrForbidden
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 128 {
		return nil, fmt.Errorf("%w: name ist erforderlich (max. 128 Zeichen)", core.ErrInvalid)
	}
	if !WebsiteSettingTypes[settingType] {
		return nil, fmt.Errorf("%w: unbekannter Typ %q", core.ErrInvalid, settingType)
	}
	language = strings.ToLower(strings.TrimSpace(language))
	if language != "" && s.languageActive != nil {
		active, err := s.languageActive(ctx, language)
		if err != nil {
			return nil, err
		}
		if !active {
			return nil, fmt.Errorf("%w: Sprache %q ist nicht installiert oder nicht aktiv", core.ErrInvalid, language)
		}
	}
	value = strings.TrimSpace(value)
	if settingType != "text" && value != "" {
		if id, err := strconv.ParseInt(value, 10, 64); err != nil || id <= 0 {
			return nil, fmt.Errorf("%w: %s-Einstellungen tragen die ID des Elements", core.ErrInvalid, settingType)
		}
	}
	// A name is unique per scope (site + name + language): creating or
	// renaming onto an existing key is rejected, never overwritten.
	existing, err := s.store.FindExact(ctx, siteID, name, language)
	if err != nil {
		return nil, err
	}
	if existing != nil && existing.ID != id {
		return nil, fmt.Errorf("%w: Eine Einstellung mit dem Schlüssel %q existiert bereits", core.ErrConflict, name)
	}
	if id > 0 {
		return s.store.Update(ctx, id, siteID, name, settingType, language, value)
	}
	return s.store.Create(ctx, siteID, name, settingType, language, value)
}

// Delete removes one setting (settings.manage).
func (s *WebsiteSettingsService) Delete(ctx context.Context, access core.UserAccess, id int64) error {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.ErrForbidden
	}
	return s.store.Delete(ctx, id)
}
