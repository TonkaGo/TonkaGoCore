package service

import (
	"context"
	"fmt"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
)

// ActiveLanguagesProvider lists the content languages, default first.
type ActiveLanguagesProvider interface {
	ListActive(ctx context.Context) ([]core.Language, error)
}

// SetActiveLanguages wires the languages of the completeness (optional;
// without them only fields without languages are rated).
func (s *ObjectService) SetActiveLanguages(provider ActiveLanguagesProvider) {
	s.activeLanguages = provider
}

func (s *ObjectService) activeLanguageCodes(ctx context.Context) ([]string, error) {
	if s.activeLanguages == nil {
		return nil, nil
	}
	languages, err := s.activeLanguages.ListActive(ctx)
	if err != nil {
		return nil, fmt.Errorf("completeness languages: %w", err)
	}
	codes := make([]string, 0, len(languages))
	for _, language := range languages {
		codes = append(codes, language.Code)
	}
	return codes, nil
}

// Completeness rates the working state of an object that the caller may
// already view. inherited is set for objects that inherit values.
func (s *ObjectService) Completeness(ctx context.Context, object *core.Object, inherited *InheritedWorkingState) ([]fields.LanguageCompleteness, error) {
	languages, err := s.activeLanguageCodes(ctx)
	if err != nil {
		return nil, err
	}
	if inherited != nil {
		return fields.Completeness(inherited.Definition, inherited.EffectiveData, languages), nil
	}
	_, class, err := s.mustObjectWithClass(ctx, object.ID)
	if err != nil {
		return nil, err
	}
	data, err := s.storedObjectData(ctx, object)
	if err != nil {
		return nil, err
	}
	return fields.Completeness(*class, data, languages), nil
}
