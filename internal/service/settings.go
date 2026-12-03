package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/patina-cms/patina/internal/core"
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
	DeleteTranslation(ctx context.Context, key string) error
}

// SystemSetting describes one editable system setting for the studio.
type SystemSetting struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Kind limits the input: "text" or "date_format".
	Kind string `json:"kind"`
}

// systemSettingCatalog is the whitelist of editable settings; everything
// else is read-only (no arbitrary key injection).
var systemSettingCatalog = []SystemSetting{
	{Key: "site_name", Label: "Name der Site", Kind: "text"},
	{Key: "date_format", Label: "Datumsformat", Kind: "date_format"},
}

// SystemSettingCatalog returns the editable settings metadata.
func SystemSettingCatalog() []SystemSetting {
	return append([]SystemSetting(nil), systemSettingCatalog...)
}

// SettingsService manages system settings and shared translations.
// Reads are open to logged in users (the site renderer needs the
// texts); writes require settings.manage.
type SettingsService struct {
	store SettingsStore
}

func NewSettingsService(store SettingsStore) *SettingsService {
	return &SettingsService{store: store}
}

// ValueOf reads one setting as string (empty when missing).
func (s *SettingsService) ValueOf(ctx context.Context, key string) string {
	rows, err := s.store.List(ctx)
	if err != nil {
		return ""
	}
	for _, row := range rows {
		if row.Key != key {
			continue
		}
		var value string
		if err := json.Unmarshal(row.Value, &value); err == nil {
			return value
		}
	}
	return ""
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
	encoded, err := json.Marshal(value)
	if err != nil {
		return &ValidationError{Message: "Ungültiger Wert.", Fields: map[string][]string{"value": {"invalid"}}}
	}
	if entry.Kind == "date_format" {
		if text, ok := value.(string); !ok || text == "" {
			return &ValidationError{Message: "Datumsformat erforderlich.", Fields: map[string][]string{"value": {"required"}}}
		}
	}
	return s.store.Upsert(ctx, key, encoded)
}

// Translations returns every shared translation text.
func (s *SettingsService) Translations(ctx context.Context) ([]core.Translation, error) {
	return s.store.Translations(ctx)
}

// TranslationsByLanguage returns the texts of one language.
func (s *SettingsService) TranslationsByLanguage(ctx context.Context, language string) ([]core.Translation, error) {
	return s.store.TranslationsByLanguage(ctx, language)
}

// UpsertTranslation stores or replaces one text; the key must be an
// identifier and the language must exist in the languages table.
func (s *SettingsService) UpsertTranslation(ctx context.Context, access core.UserAccess, translation core.Translation) error {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.ErrForbidden
	}
	fields := map[string][]string{}
	key := strings.TrimSpace(translation.Key)
	if key == "" || !isTranslationKey(key) {
		fields["key"] = []string{"invalid"}
	}
	if strings.TrimSpace(translation.Text) == "" {
		fields["text"] = []string{"required"}
	}
	if len(fields) > 0 {
		return &ValidationError{Message: "Ungültige Übersetzung.", Fields: fields}
	}
	translation.Key = key
	return s.store.UpsertTranslation(ctx, translation)
}

// DeleteTranslation removes every text of a key.
func (s *SettingsService) DeleteTranslation(ctx context.Context, access core.UserAccess, key string) error {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.ErrForbidden
	}
	return s.store.DeleteTranslation(ctx, key)
}

// isTranslationKey allows dotted lowercase keys like footer.imprint.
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
