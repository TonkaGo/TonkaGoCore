package service

import (
	"context"
	"strings"

	"github.com/patina-cms/patina/internal/core"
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
func (s *LanguageService) Get(ctx context.Context, code string) (*core.Language, error) {
	return s.languages.Get(ctx, code)
}

// Create validates and stores a language.
func (s *LanguageService) Create(ctx context.Context, access core.UserAccess, language core.Language) (core.Language, error) {
	if !access.HasPermission(PermissionLanguagesManage) {
		return core.Language{}, core.ErrForbidden
	}
	if err := validateLanguage(language); err != nil {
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
	if !access.HasPermission(PermissionLanguagesManage) {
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
	if !access.HasPermission(PermissionLanguagesManage) {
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

func validateLanguage(language core.Language) error {
	fields := map[string][]string{}
	code := strings.TrimSpace(language.Code)
	if len(code) < 2 || len(code) > 10 || code != strings.ToLower(code) {
		fields["code"] = []string{"invalid"}
	}
	if strings.TrimSpace(language.Name) == "" {
		fields["name"] = []string{"required"}
	}
	if len(fields) > 0 {
		return &ValidationError{Message: "Ungültige Sprache.", Fields: fields}
	}
	return nil
}
