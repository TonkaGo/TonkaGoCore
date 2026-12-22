package service

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
)

const (
	maxGridConditions     = 10
	maxGridConditionValue = 200
)

var (
	gridNumberPattern   = regexp.MustCompile(`^-?[0-9]{1,15}(\.[0-9]{1,10})?$`)
	gridLanguagePattern = regexp.MustCompile(`^[a-z]{2,3}([_-][A-Za-z0-9]{2,8})?$`)
)

var gridOps = map[string][]string{
	core.GridKindText:   {core.GridOpContains, core.GridOpEquals, core.GridOpNotEquals},
	core.GridKindNumber: {core.GridOpEquals, core.GridOpNotEquals, core.GridOpMin, core.GridOpMax},
	core.GridKindDate:   {core.GridOpEquals, core.GridOpMin, core.GridOpMax},
	core.GridKindBool:   {core.GridOpEquals},
	core.GridKindList:   {core.GridOpContains},
}

// gridKindOf names how a field type compares. ok is false for fields that
// the grid must not filter by: password hashes would become guessable.
func gridKindOf(fieldType fields.FieldType) (kind string, ok bool) {
	switch fieldType {
	case fields.FieldPassword:
		return "", false
	case fields.FieldNumber, fields.FieldSlider:
		return core.GridKindNumber, true
	case fields.FieldDate, fields.FieldDateTime:
		return core.GridKindDate, true
	case fields.FieldCheckbox, fields.FieldNewsletterActive, fields.FieldNewsletterConfirmed:
		return core.GridKindBool, true
	case fields.FieldMultiselect, fields.FieldCountries, fields.FieldLanguages:
		return core.GridKindList, true
	case fields.FieldInput, fields.FieldTextarea, fields.FieldWysiwyg, fields.FieldSelect, fields.FieldEmail,
		fields.FieldFirstname, fields.FieldLastname, fields.FieldGender, fields.FieldCountry, fields.FieldLanguage,
		fields.FieldColor, fields.FieldTime, fields.FieldURLSlug:
		return core.GridKindText, true
	default:
		return core.GridKindOther, true
	}
}

// checkGridConditions validates the conditions against the class and fills
// in how each one compares.
func (s *ObjectService) checkGridConditions(ctx context.Context, classKey string, conditions []core.GridCondition) ([]core.GridCondition, error) {
	if len(conditions) == 0 {
		return nil, nil
	}
	if len(conditions) > maxGridConditions {
		return nil, fmt.Errorf("%w: At most %d conditions are possible", core.ErrInvalid, maxGridConditions)
	}
	if classKey == "" {
		return nil, fmt.Errorf("%w: Field conditions need a class", core.ErrInvalid)
	}
	class, err := s.classes.GetByKey(ctx, classKey)
	if err != nil {
		return nil, err
	}
	if class == nil {
		return nil, core.ErrNotFound
	}
	definition, err := ParsedDefinition(*class)
	if err != nil {
		return nil, err
	}
	checked := make([]core.GridCondition, 0, len(conditions))
	for _, condition := range conditions {
		field := definition.Field(condition.Field)
		if field == nil {
			return nil, fmt.Errorf("%w: Unknown field %s", core.ErrInvalid, condition.Field)
		}
		kind, ok := gridKindOf(field.FieldType)
		if !ok {
			return nil, fmt.Errorf("%w: Unknown field %s", core.ErrInvalid, condition.Field)
		}
		condition.Kind = kind
		condition.Value = strings.TrimSpace(condition.Value)
		if !field.Localized {
			condition.Language = ""
		} else if !gridLanguagePattern.MatchString(condition.Language) {
			return nil, fmt.Errorf("%w: Field %s needs a language", core.ErrInvalid, condition.Field)
		}
		if condition.Op == core.GridOpEmpty || condition.Op == core.GridOpNotEmpty {
			condition.Value = ""
			checked = append(checked, condition)
			continue
		}
		if !slices.Contains(gridOps[kind], condition.Op) || !validGridValue(kind, condition.Value) {
			return nil, fmt.Errorf("%w: Invalid condition for field %s", core.ErrInvalid, condition.Field)
		}
		checked = append(checked, condition)
	}
	return checked, nil
}

func validGridValue(kind, value string) bool {
	if value == "" || !utf8.ValidString(value) || strings.ContainsRune(value, 0) || utf8.RuneCountInString(value) > maxGridConditionValue {
		return false
	}
	switch kind {
	case core.GridKindNumber:
		return gridNumberPattern.MatchString(value)
	case core.GridKindDate:
		return validGridDate(value)
	case core.GridKindBool:
		return value == "true" || value == "false"
	}
	return true
}

func validGridDate(value string) bool {
	_, err := time.Parse(time.DateOnly, value)
	return err == nil
}
