package service

// Bulk editing of the grids. Each element passes the same checks as a
// single edit: rights, write protection, locked fields, class validation,
// hooks and versions. One failure never stops or undoes the others.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
)

// MaxBulkElements caps the elements of one bulk request.
const MaxBulkElements = 100

// bulkFieldTypes are the class fields that one plain value describes.
var bulkFieldTypes = []fields.FieldType{
	fields.FieldInput, fields.FieldTextarea, fields.FieldNumber, fields.FieldCheckbox, fields.FieldSelect, fields.FieldDate,
}

// workingVersion returns the newest version number (0: none yet). Saving
// against it refuses the write when somebody else saves in between.
func (s *ObjectService) workingVersion(ctx context.Context, objectID int64) (int, error) {
	history, err := s.versions.List(ctx, core.ElementObject, objectID)
	if err != nil || len(history) == 0 {
		return 0, err
	}
	return history[0].Number, nil
}

// SetField sets one class field of an object. For localized fields only
// the given language changes; an empty value clears the field.
func (s *ObjectService) SetField(ctx context.Context, access core.UserAccess, userID, objectID int64, name, language string, value any) error {
	object, class, err := s.mustObjectWithClass(ctx, objectID)
	if err != nil {
		return err
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightSave); err != nil {
		return err
	}
	field := class.Field(name)
	if field == nil || !slices.Contains(bulkFieldTypes, field.FieldType) {
		return fmt.Errorf("%w: Unknown field %s", core.ErrInvalid, name)
	}
	version, err := s.workingVersion(ctx, objectID)
	if err != nil {
		return err
	}
	if field.Localized {
		if !gridLanguagePattern.MatchString(language) {
			return fmt.Errorf("%w: Field %s needs a language", core.ErrInvalid, name)
		}
		// Inherited objects return their own values here, so the other
		// languages stay inherited.
		data, err := s.storedObjectData(ctx, object)
		if err != nil {
			return err
		}
		current, _ := data[name].(map[string]any)
		merged := make(map[string]any, len(current)+1)
		maps.Copy(merged, current)
		merged[language] = value
		value = merged
	}
	_, err = s.Patch(ctx, access, userID, objectID, map[string]any{name: value}, version)
	return err
}

// SetPublished publishes or unpublishes the working state of an object.
func (s *ObjectService) SetPublished(ctx context.Context, access core.UserAccess, userID, objectID int64, published bool) error {
	version, err := s.workingVersion(ctx, objectID)
	if err != nil {
		return err
	}
	if published {
		_, err = s.Publish(ctx, access, userID, objectID, version)
	} else {
		_, err = s.Unpublish(ctx, access, userID, objectID, version)
	}
	return err
}

// assetTextFields are the metadata a bulk edit may set; true marks the
// ones that hold one text per language.
var assetTextFields = map[string]bool{"title": true, "alt": true, "seo_description": true, "copyright": false, "license": false, "license_until": false}

const maxAssetText = 2000

// SetMetadataText sets one metadata text of an asset and keeps all other
// metadata. An empty value removes it.
func (s *AssetService) SetMetadataText(ctx context.Context, access core.UserAccess, userID, id int64, name, language, value string) error {
	localized, ok := assetTextFields[name]
	if !ok {
		return fmt.Errorf("%w: Unknown field %s", core.ErrInvalid, name)
	}
	if localized && !gridLanguagePattern.MatchString(language) {
		return fmt.Errorf("%w: Field %s needs a language", core.ErrInvalid, name)
	}
	value = strings.TrimSpace(value)
	if !utf8.ValidString(value) || strings.ContainsRune(value, 0) || utf8.RuneCountInString(value) > maxAssetText {
		return fmt.Errorf("%w: The text is too long or invalid", core.ErrInvalid)
	}
	asset, err := s.assets.Get(ctx, id)
	if err != nil {
		return err
	}
	if asset == nil {
		return core.ErrNotFound
	}
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightSave); err != nil {
		return err
	}
	if asset.Type == core.AssetTypeFolder {
		return fmt.Errorf("%w: Folders have no metadata", core.ErrInvalid)
	}
	metadata := map[string]any{}
	if len(asset.Metadata) > 0 {
		if decoded, ok := decodeWithNumbers(asset.Metadata).(map[string]any); ok && decoded != nil {
			metadata = decoded
		}
	}
	if localized {
		texts := map[string]any{}
		switch current := metadata[name].(type) {
		case map[string]any:
			maps.Copy(texts, current)
		case string:
			// A plain text is valid for every language and stays that way.
			if current != "" {
				texts[""] = current
			}
		}
		if value == "" {
			delete(texts, language)
		} else {
			texts[language] = value
		}
		metadata[name] = texts
	} else if value == "" {
		delete(metadata, name)
	} else {
		metadata[name] = value
	}
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("encode asset metadata: %w", err)
	}
	_, err = s.UpdateMetadata(ctx, access, userID, id, encoded)
	return err
}
