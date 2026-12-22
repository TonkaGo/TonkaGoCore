package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// Permission guarding system settings and translations (ARCHITECTURE.md
// §15).
const PermissionSettingsManage = "settings.manage"

// SettingsStore is the persistence the settings service needs.
type SettingsStore interface {
	List(ctx context.Context) ([]core.Setting, error)
	Upsert(ctx context.Context, key string, value json.RawMessage) error
	Translations(ctx context.Context) ([]core.Translation, error)
	TranslationsByLanguage(ctx context.Context, language string) ([]core.Translation, error)
	UpsertTranslation(ctx context.Context, translation core.Translation) error
	DeleteTranslation(ctx context.Context, domain, key string) error
	InsertMissingTranslation(ctx context.Context, translation core.Translation) error
	EnsureStudioLanguage(ctx context.Context, code string) error
}

// SystemSetting describes one editable system setting for the studio.
type SystemSetting struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Kind limits the input: "text", "checkbox", "number", "mail_list",
	// "date_format" or "studio_style".
	Kind string `json:"kind"`
	// Min/Max bound number settings (nil = unbounded).
	Min *int `json:"min,omitempty"`
	Max *int `json:"max,omitempty"`
	// Default is shown (and applied by readers) when no stored
	// value exists yet (nil = no default).
	Default any `json:"default,omitempty"`
}

// intPointer is a small helper for the catalog bounds.
func intPointer(value int) *int { return &value }

// systemSettingCatalog is the whitelist of editable settings; everything
// else is read-only (no arbitrary key injection).
var systemSettingCatalog = []SystemSetting{
	{Key: "site_name", Label: "Site name", Kind: "text"},
	{Key: "date_format", Label: "Date format", Kind: "date_format"},
	{Key: settingStudioStyle, Label: "Default colour style", Kind: "studio_style"},
	{Key: "translations.debug", Label: "Mark translations (debug)", Kind: "checkbox"},
	{Key: "documents.autosave_enabled", Label: "Save documents automatically", Kind: "checkbox", Default: true},
	{Key: "mail.debug_to", Label: "Debug email addresses", Kind: "mail_list"},
	{Key: "versions.keep_steps_documents", Label: "Documents: newest versions to keep", Kind: "number", Min: intPointer(1), Max: intPointer(500), Default: 10},
	{Key: "versions.keep_days_documents", Label: "Documents: days to keep versions", Kind: "number", Min: intPointer(1), Max: intPointer(3650)},
	{Key: "versions.keep_steps_assets", Label: "Assets: newest versions to keep", Kind: "number", Min: intPointer(1), Max: intPointer(500), Default: 10},
	{Key: "versions.keep_days_assets", Label: "Assets: days to keep versions", Kind: "number", Min: intPointer(1), Max: intPointer(3650)},
	{Key: "versions.keep_steps_objects", Label: "Objects: newest versions to keep", Kind: "number", Min: intPointer(1), Max: intPointer(500), Default: 10},
	{Key: "versions.keep_days_objects", Label: "Objects: days to keep versions", Kind: "number", Min: intPointer(1), Max: intPointer(3650)},
	{Key: "versions.keep_steps_emails", Label: "Email log: newest emails to keep", Kind: "number", Min: intPointer(1), Max: intPointer(10000000), Default: DefaultMailLogKeep},
	{Key: "versions.keep_days_emails", Label: "Email log: days to keep", Kind: "number", Min: intPointer(1), Max: intPointer(3650)},
	{Key: "versions.cleanup_enabled", Label: "Automatic version cleanup", Kind: "checkbox"},
	{Key: "storage.cleanup_enabled", Label: "Clean expired temporary files", Kind: "checkbox", Default: true},
	{Key: "recyclebin.cleanup_enabled", Label: "Automatic trash cleanup", Kind: "checkbox", Default: true},
	{Key: "recyclebin.keep_days", Label: "Trash: days to keep", Kind: "number", Min: intPointer(0), Max: intPointer(3650), Default: 30},
	{Key: "tree.page_size", Label: "Entries per tree page", Kind: "number", Min: intPointer(10), Max: intPointer(100)},
}

// SystemSettingCatalog returns the editable settings metadata.
func SystemSettingCatalog() []SystemSetting {
	return append([]SystemSetting(nil), systemSettingCatalog...)
}

// SettingsService manages system settings and shared translations.
// Reads are open to logged in users (the site renderer needs the
// texts); writes require settings.manage.
type SettingsService struct {
	store  SettingsStore
	styles StudioStyles
}

// UseStudioStyles sets the colour styles that the setting accepts.
func (s *SettingsService) UseStudioStyles(styles StudioStyles) { s.styles = styles }

func NewSettingsService(store SettingsStore) *SettingsService {
	return &SettingsService{store: store}
}

// ValueOf reads one setting as string (empty when missing).
func (s *SettingsService) ValueOf(ctx context.Context, key string) string {
	value, _ := s.ReadValue(ctx, key)
	return value
}

// ReadValue lets callers distinguish a failed read from a missing setting.
func (s *SettingsService) ReadValue(ctx context.Context, key string) (string, error) {
	rows, err := s.store.List(ctx)
	if err != nil {
		return "", err
	}
	for _, row := range rows {
		if row.Key != key {
			continue
		}
		var value string
		if err := json.Unmarshal(row.Value, &value); err == nil {
			return value, nil
		}
	}
	return "", nil
}

// Catalog returns the editable settings with their current values.
func (s *SettingsService) Catalog(ctx context.Context) ([]map[string]any, error) {
	rows, err := s.store.List(ctx)
	if err != nil {
		return nil, err
	}
	values := make(map[string]json.RawMessage, len(rows))
	for _, row := range rows {
		values[row.Key] = row.Value
	}
	catalog := make([]map[string]any, 0, len(systemSettingCatalog))
	for _, entry := range systemSettingCatalog {
		value := any(nil)
		if entry.Default != nil {
			value = entry.Default
		}
		if raw, ok := values[entry.Key]; ok {
			var decoded any
			if err := json.Unmarshal(raw, &decoded); err == nil {
				value = decoded
			}
		}
		catalog = append(catalog, map[string]any{
			"key":   entry.Key,
			"label": entry.Label,
			"kind":  entry.Kind,
			"value": value,
		})
	}
	return catalog, nil
}

// UpdateSetting stores one whitelisted setting.
func (s *SettingsService) UpdateSetting(ctx context.Context, access core.UserAccess, key string, value any) error {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.ErrForbidden
	}
	var entry *SystemSetting
	for i := range systemSettingCatalog {
		if systemSettingCatalog[i].Key == key {
			entry = &systemSettingCatalog[i]
			break
		}
	}
	if entry == nil {
		return fmt.Errorf("%w: unknown setting %s", core.ErrNotFound, key)
	}
	if err := validateSettingValue(entry, value); err != nil {
		return err
	}
	// An empty value follows config/studio.yaml.
	if key, _ := value.(string); entry.Kind == "studio_style" && key != "" && !s.styles.Selectable(key) {
		return &ValidationError{Message: "Invalid value.", Fields: map[string][]string{"value": {"invalid"}}}
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return &ValidationError{Message: "Invalid value.", Fields: map[string][]string{"value": {"invalid"}}}
	}
	return s.store.Upsert(ctx, key, encoded)
}

// validateSettingValue checks the value shape per kind.
func validateSettingValue(entry *SystemSetting, value any) error {
	fields := map[string][]string{}
	switch entry.Kind {
	case "studio_style":
		if _, ok := value.(string); !ok {
			fields["value"] = []string{"invalid"}
		}
	case "date_format":
		if text, ok := value.(string); !ok || text == "" {
			fields["value"] = []string{"required"}
		}
	case "checkbox":
		if _, ok := value.(bool); !ok {
			fields["value"] = []string{"invalid"}
		}
	case "number":
		if value == nil {
			// Unset: the setting falls back to ENV or the default.
			break
		}
		// decodeJSON uses json.Number so integers stay integers.
		number, ok := value.(json.Number)
		if !ok {
			if decoded, isFloat := value.(float64); isFloat {
				number = json.Number(fmt.Sprintf("%g", decoded))
			} else {
				fields["value"] = []string{"invalid"}
				break
			}
		}
		parsed, parseErr := number.Float64()
		if parseErr != nil {
			fields["value"] = []string{"invalid"}
			break
		}
		if entry.Min != nil && parsed < float64(*entry.Min) {
			fields["value"] = []string{"min"}
		}
		if entry.Max != nil && parsed > float64(*entry.Max) {
			fields["value"] = []string{"max"}
		}
	case "mail_list":
		text, ok := value.(string)
		if !ok {
			fields["value"] = []string{"invalid"}
			break
		}
		for _, address := range strings.Split(text, ",") {
			address = strings.TrimSpace(address)
			if address == "" {
				continue
			}
			if !validMailbox(address) {
				fields["value"] = append(fields["value"], "invalid_mailbox")
			}
		}
	}
	if len(fields) > 0 {
		return &ValidationError{Message: "Invalid value.", Fields: fields}
	}
	return nil
}

// BoolOf reads one setting as boolean (false when missing or not a
// boolean).
func (s *SettingsService) BoolOf(ctx context.Context, key string) bool {
	return s.BoolWithDefault(ctx, key, false)
}

// BoolWithDefault reads one setting as boolean with an explicit default
// for missing entries.
func (s *SettingsService) BoolWithDefault(ctx context.Context, key string, fallback bool) bool {
	raw, ok := s.rawValue(ctx, key)
	if !ok {
		return fallback
	}
	value, err := json.Marshal(raw)
	if err != nil {
		return fallback
	}
	var parsed bool
	if json.Unmarshal(value, &parsed) != nil {
		return fallback
	}
	return parsed
}

// IntOf reads one setting as integer (0 when missing or out of range).
func (s *SettingsService) IntOf(ctx context.Context, key string) (int, bool) {
	raw, ok := s.rawValue(ctx, key)
	if !ok {
		return 0, false
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return 0, false
	}
	var parsed int
	if json.Unmarshal(encoded, &parsed) != nil {
		return 0, false
	}
	return parsed, true
}

// rawValue loads the stored value of one setting.
func (s *SettingsService) rawValue(ctx context.Context, key string) (any, bool) {
	rows, err := s.store.List(ctx)
	if err != nil {
		return nil, false
	}
	for _, row := range rows {
		if row.Key != key {
			continue
		}
		var value any
		if json.Unmarshal(row.Value, &value) == nil {
			return value, true
		}
	}
	return nil, false
}

// Translations returns every shared translation text.
func (s *SettingsService) Translations(ctx context.Context) ([]core.Translation, error) {
	return s.store.Translations(ctx)
}

// TranslationsByLanguage returns the texts of one language.
func (s *SettingsService) TranslationsByLanguage(ctx context.Context, language string) ([]core.Translation, error) {
	return s.store.TranslationsByLanguage(ctx, language)
}

// UpsertTranslation stores or replaces one text in a domain.
func (s *SettingsService) UpsertTranslation(ctx context.Context, access core.UserAccess, translation core.Translation) error {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.ErrForbidden
	}
	fields := map[string][]string{}
	key := strings.TrimSpace(translation.Key)
	if key == "" || len(key) > 1024 || strings.ContainsRune(key, 0) {
		fields["key"] = []string{"invalid"}
	}
	translation.Domain = translationDomain(translation.Domain)
	if len(translation.Domain) > 64 || !isTranslationKey(translation.Domain) {
		fields["domain"] = []string{"invalid"}
	}
	if strings.TrimSpace(translation.Text) == "" {
		fields["text"] = []string{"required"}
	}
	if len(fields) > 0 {
		return &ValidationError{Message: "Invalid translation.", Fields: fields}
	}
	translation.Key = key
	return s.store.UpsertTranslation(ctx, translation)
}

// DeleteTranslation removes every text of a key.
func (s *SettingsService) DeleteTranslation(ctx context.Context, access core.UserAccess, key string, domains ...string) error {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.ErrForbidden
	}
	domain := "messages"
	if len(domains) > 0 {
		domain = translationDomain(domains[0])
	}
	if len(domain) > 64 || !isTranslationKey(domain) {
		return &ValidationError{Message: "Invalid translation domain.", Fields: map[string][]string{"domain": {"invalid"}}}
	}
	return s.store.DeleteTranslation(ctx, domain, key)
}

func translationDomain(domain string) string {
	if domain == "" {
		return "messages"
	}

	return domain
}

// RecordTranslation registers an explicitly requested missing source text.
func (s *SettingsService) RecordTranslation(ctx context.Context, domain, key, language string) error {
	domain = translationDomain(domain)
	key = strings.TrimSpace(key)
	if len(domain) > 64 || !isTranslationKey(domain) || key == "" || len(key) > 1024 || strings.ContainsRune(key, 0) || language == "" {
		return &ValidationError{Message: "Invalid translation."}
	}
	return s.store.InsertMissingTranslation(ctx, core.Translation{
		Domain: domain, Key: key, Language: language, Text: key,
	})
}

// ShippedCatalogRows returns the catalog rows currently shipped with
// the application state (core, bundles, bricks); brick rows are rebuilt
// so a reloaded brick set is reflected.
func ShippedCatalogRows(stateRows []core.Translation, bricks []core.BrickType) ([]core.Translation, error) {
	brickRows, err := BrickTranslationRows(bricks)
	if err != nil {
		return nil, err
	}
	return append(append([]core.Translation{}, stateRows...), brickRows...), nil
}

// InstallCatalog installs shipped catalog rows (core, bundles, bricks):
// missing keys are added; with overwrite existing catalog texts are
// replaced. Rows with an invalid domain, key or empty text abort the
// installation. Studio-domain rows are stored with CMS languages
// independently of the site languages.
func (s *SettingsService) InstallCatalog(ctx context.Context, rows []core.Translation, overwrite bool) (int, error) {
	installed := 0
	admin := core.UserAccess{IsAdmin: true}
	ensuredLanguages := map[string]bool{}
	ensureLanguage := func(language string) error {
		if ensuredLanguages[language] {
			return nil
		}
		ensuredLanguages[language] = true
		return s.store.EnsureStudioLanguage(ctx, language)
	}
	for _, row := range rows {
		if len(row.Domain) > 64 || !isTranslationKey(row.Domain) {
			return installed, fmt.Errorf("%w: invalid catalog domain %q", core.ErrInvalid, row.Domain)
		}
		key := strings.TrimSpace(row.Key)
		if key == "" || len(key) > 1024 || strings.ContainsRune(key, 0) {
			return installed, fmt.Errorf("%w: invalid catalog key %q", core.ErrInvalid, row.Key)
		}
		if strings.TrimSpace(row.Text) == "" {
			return installed, fmt.Errorf("%w: empty catalog text for %q", core.ErrInvalid, key)
		}
		row.Key = key
		if row.Domain == "studio" {
			if err := ensureLanguage(row.Language); err != nil {
				return installed, fmt.Errorf("ensure studio language %q: %w", row.Language, err)
			}
		}
		if overwrite {
			if err := s.UpsertTranslation(ctx, admin, row); err != nil {
				if row.Domain != "studio" && errors.Is(err, core.ErrInvalid) {
					continue
				}
				return installed, fmt.Errorf("overwrite catalog %s/%s: %w", row.Domain, row.Key, err)
			}
		} else if err := s.store.InsertMissingTranslation(ctx, row); err != nil {
			if row.Domain != "studio" && errors.Is(err, core.ErrInvalid) {
				continue
			}
			return installed, fmt.Errorf("install catalog %s/%s: %w", row.Domain, row.Key, err)
		}
		installed++
	}
	return installed, nil
}

// isTranslationKey allows dotted lowercase domain names.
func isTranslationKey(key string) bool {
	for _, part := range strings.Split(key, ".") {
		if part == "" {
			return false
		}
		for i := 0; i < len(part); i++ {
			c := part[i]
			asciiLower := c >= 'a' && c <= 'z'
			asciiDigit := c >= '0' && c <= '9'
			if !asciiLower && !asciiDigit && c != '_' {
				return false
			}
		}
	}
	return true
}
