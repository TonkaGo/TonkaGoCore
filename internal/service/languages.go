package service

import (
	"context"
	"regexp"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// Permission guarding language management (ARCHITECTURE.md §5.2).
const PermissionLanguagesManage = "languages.manage"

// LanguageStore is the persistence the language service needs.
type LanguageStore interface {
	List(ctx context.Context) ([]core.Language, error)
	ListActive(ctx context.Context) ([]core.Language, error)
	Get(ctx context.Context, code string) (*core.Language, error)
	Insert(ctx context.Context, language core.Language) (core.Language, error)
	Update(ctx context.Context, language core.Language) (core.Language, error)
	ClearDefault(ctx context.Context, keepCode string) error
	Delete(ctx context.Context, code string) error
}

// LanguageService manages the configured CMS languages. Reads are open to
// every logged in user (the studio needs the list for the language
// switcher); mutations require languages.manage.
type LanguageService struct {
	languages LanguageStore
}

func NewLanguageService(languages LanguageStore) *LanguageService {
	return &LanguageService{languages: languages}
}

// List returns all languages, default first.
func (s *LanguageService) List(ctx context.Context) ([]core.Language, error) {
	return s.languages.List(ctx)
}

// ListActive returns the active languages, default first; the studio
// uses it for the object language switcher.
func (s *LanguageService) ListActive(ctx context.Context) ([]core.Language, error) {
	return s.languages.ListActive(ctx)
}

// Get returns nil when the language does not exist.
// IsActive reports whether a language is installed (configured) and active.
func (s *LanguageService) IsActive(ctx context.Context, code string) (bool, error) {
	language, err := s.Get(ctx, code)
	if err != nil || language == nil {
		return false, err
	}
	return language.Active, nil
}

func (s *LanguageService) Get(ctx context.Context, code string) (*core.Language, error) {
	return s.languages.Get(ctx, code)
}

// Create validates and stores a language.
func (s *LanguageService) Create(ctx context.Context, access core.UserAccess, language core.Language) (core.Language, error) {
	if !access.AllowsSite(PermissionLanguagesManage, 0) {
		return core.Language{}, core.ErrForbidden
	}
	if err := validateLanguage(language); err != nil {
		return core.Language{}, err
	}
	if err := s.validateFallbackRules(ctx, language.Code, language); err != nil {
		return core.Language{}, err
	}
	created, err := s.languages.Insert(ctx, language)
	if err != nil {
		return core.Language{}, err
	}
	if created.IsDefault {
		if err := s.languages.ClearDefault(ctx, created.Code); err != nil {
			return core.Language{}, err
		}
	}
	return created, nil
}

// Update replaces a language; the code is immutable.
func (s *LanguageService) Update(ctx context.Context, access core.UserAccess, code string, language core.Language) (core.Language, error) {
	if !access.AllowsSite(PermissionLanguagesManage, 0) {
		return core.Language{}, core.ErrForbidden
	}
	existing, err := s.languages.Get(ctx, code)
	if err != nil {
		return core.Language{}, err
	}
	if existing == nil {
		return core.Language{}, core.ErrNotFound
	}
	language.Code = code
	if err := validateLanguage(language); err != nil {
		return core.Language{}, err
	}
	if err := s.validateFallbackRules(ctx, code, language); err != nil {
		return core.Language{}, err
	}
	updated, err := s.languages.Update(ctx, language)
	if err != nil {
		return core.Language{}, err
	}
	if updated.IsDefault {
		if err := s.languages.ClearDefault(ctx, updated.Code); err != nil {
			return core.Language{}, err
		}
	}
	return updated, nil
}

// Delete removes a language; the default language cannot be deleted.
func (s *LanguageService) Delete(ctx context.Context, access core.UserAccess, code string) error {
	if !access.AllowsSite(PermissionLanguagesManage, 0) {
		return core.ErrForbidden
	}
	existing, err := s.languages.Get(ctx, code)
	if err != nil {
		return err
	}
	if existing == nil {
		return core.ErrNotFound
	}
	if existing.IsDefault {
		return core.ErrConflict
	}
	return s.languages.Delete(ctx, code)
}

// validateLanguage checks the shape; Create and Update run the
// fallback/mandatory rules against the stored set afterwards.
// languageCodePattern allows language tags such as de, de_at or zh-hant.
// Dots and slashes are refused: the code is a URL path segment in the
// studio and in routes.
var languageCodePattern = regexp.MustCompile(`^[a-z]{2,3}([_-][a-z0-9]{1,8})*$`)

func validateLanguage(language core.Language) error {
	fields := map[string][]string{}
	code := strings.TrimSpace(language.Code)
	if len(code) < 2 || len(code) > 10 || !languageCodePattern.MatchString(code) {
		fields["code"] = []string{"invalid"}
	}
	if strings.TrimSpace(language.Name) == "" {
		fields["name"] = []string{"required"}
	}
	if len(fields) > 0 {
		return &ValidationError{Message: "Invalid language.", Fields: fields}
	}
	return nil
}

// validateFallbackRules rejects unknown fallback codes, duplicates,
// self-references and cycles across the whole language set.
func (s *LanguageService) validateFallbackRules(ctx context.Context, code string, language core.Language) error {
	all, err := s.languages.List(ctx)
	if err != nil {
		return err
	}
	known := make(map[string]bool, len(all))
	fallbacksOf := make(map[string][]string, len(all)+1)
	for _, entry := range all {
		known[entry.Code] = true
		fallbacksOf[entry.Code] = entry.Fallbacks
	}
	if code != "" {
		known[code] = true
		fallbacksOf[code] = language.Fallbacks
	}
	fields := map[string][]string{}
	seen := map[string]bool{}
	for _, fallback := range language.Fallbacks {
		if fallback == code || seen[fallback] {
			fields["fallbacks"] = append(fields["fallbacks"], fallback)
			continue
		}
		if !known[fallback] {
			fields["fallbacks"] = append(fields["fallbacks"], "unknown:"+fallback)
		}
		seen[fallback] = true
	}
	if len(fields) > 0 {
		return &ValidationError{Message: "Invalid fallback languages.", Fields: fields}
	}
	// Cycle detection over the stored set plus the pending change.
	if reaches(fallbacksOf, code, map[string]bool{}) {
		return &ValidationError{Message: "The fallback chain contains a cycle.", Fields: map[string][]string{"fallbacks": {"cycle"}}}
	}
	return nil
}

// reaches reports whether target is reachable through fallback chains
// starting at code (code itself counts as reached: self-reference).
func reaches(fallbacksOf map[string][]string, code string, visited map[string]bool) bool {
	if code == "" {
		return false
	}
	if visited[code] {
		return true
	}
	visited[code] = true
	for _, fallback := range fallbacksOf[code] {
		if reaches(fallbacksOf, fallback, visited) {
			return true
		}
	}
	return false
}

// MandatoryLanguages returns the codes flagged mandatory (active
// languages only).
func (s *LanguageService) MandatoryLanguages(ctx context.Context) ([]string, error) {
	all, err := s.languages.List(ctx)
	if err != nil {
		return nil, err
	}
	mandatory := make([]string, 0, 2)
	for _, language := range all {
		if language.Active && language.IsMandatory {
			mandatory = append(mandatory, language.Code)
		}
	}
	return mandatory, nil
}

// ExportLanguage returns one language by code for the portable
// document (no permission check — reads already gate the caller).
func (s *LanguageService) ExportLanguage(ctx context.Context, code string) (core.Language, error) {
	language, err := s.Get(ctx, code)
	if err != nil {
		return core.Language{}, err
	}
	if language == nil {
		return core.Language{}, core.ErrNotFound
	}
	return *language, nil
}

// ImportLanguage creates or updates a language from a portable
// document (languages.manage).
func (s *LanguageService) ImportLanguage(ctx context.Context, access core.UserAccess, language core.Language) (core.Language, error) {
	if !access.AllowsSite(PermissionLanguagesManage, 0) {
		return core.Language{}, core.ErrForbidden
	}
	existing, err := s.Get(ctx, language.Code)
	if err != nil {
		return core.Language{}, err
	}
	if existing == nil {
		return s.Create(ctx, access, language)
	}
	return s.Update(ctx, access, language.Code, language)
}
