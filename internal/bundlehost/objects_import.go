package bundlehost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

var _ bundle.ObjectImportHost = (*Host)(nil)

// ObjectID implements bundle.ObjectImportHost.
func (h *Host) ObjectID(ctx context.Context, access bundle.Access, path string) (int64, error) {
	if !access.Valid() {
		return 0, bundle.ErrNoAccess
	}
	object, err := h.objects.GetByPath(ctx, h.toCoreAccess(access), path)
	if errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrForbidden) {
		return 0, nil
	}
	if err != nil || object == nil {
		return 0, err
	}
	return object.ID, nil
}

// ImportObject implements bundle.ObjectImportHost.
func (h *Host) ImportObject(ctx context.Context, access bundle.Access, row bundle.ObjectImport, dryRun bool) (result bundle.ObjectImportResult, writeErr error) {
	ctx = h.writeContext(ctx, access, "ImportObject")
	defer h.deniedWrite(ctx, &writeErr)
	if !access.Valid() || access.IsSystem() {
		return result, bundle.ErrNoAccess
	}
	data, err := service.JSONObjectData(row.Data)
	if err != nil {
		return result, err
	}
	coreAccess := h.toCoreAccess(access)
	if err := h.resolvePaths(ctx, coreAccess, row.ClassKey, data); err != nil {
		result.Problems = importProblems(err)
		return result, err
	}
	outcome, err := h.objects.ImportObjectRow(ctx, coreAccess, access.UserID(), row.ClassKey, service.ObjectRow{
		ID: row.ID, ParentPath: row.ParentPath, Key: row.Key, Data: data, Publish: row.Publish,
	}, dryRun)
	return bundle.ObjectImportResult{
		ID: outcome.ID, Path: outcome.Path, Action: outcome.Action, Changed: outcome.Changed, Problems: importProblems(err),
	}, err
}

func importProblems(err error) map[string][]string {
	var values *fields.ValidationErrors
	if errors.As(err, &values) {
		return values.Fields()
	}
	var single *service.ValidationError
	if errors.As(err, &single) {
		return single.Fields
	}
	return nil
}

// resolvePaths replaces paths in reference fields by ids. A path outside
// the view rights is reported like a missing one.
func (h *Host) resolvePaths(ctx context.Context, access core.UserAccess, classKey string, data map[string]any) error {
	class, err := h.classes.ByKey(ctx, classKey)
	if err != nil {
		return err
	}
	if class == nil {
		return fmt.Errorf("%w: Class %s not found", core.ErrNotFound, classKey)
	}
	definition, err := service.ParsedDefinition(*class)
	if err != nil {
		return err
	}
	for _, field := range definition.Fields {
		value, given := data[field.Name]
		if !given {
			continue
		}
		var lookup func(string) (any, error)
		switch field.FieldType {
		case fields.FieldAsset, fields.FieldAssets:
			lookup = func(path string) (any, error) {
				asset, err := h.assets.GetByPath(ctx, access, path)
				if err != nil && !errors.Is(err, core.ErrNotFound) && !errors.Is(err, core.ErrForbidden) {
					return nil, err
				}
				if err != nil || asset == nil {
					return nil, fmt.Errorf("%w: File %s not found", core.ErrNotFound, path)
				}
				return json.Number(strconv.FormatInt(asset.ID, 10)), nil
			}
		case fields.FieldRelation, fields.FieldRelations:
			lookup = func(path string) (any, error) {
				object, err := h.objects.GetByPath(ctx, access, path)
				if err != nil && !errors.Is(err, core.ErrNotFound) && !errors.Is(err, core.ErrForbidden) {
					return nil, err
				}
				if err != nil || object == nil {
					return nil, fmt.Errorf("%w: Object %s not found", core.ErrNotFound, path)
				}
				return json.Number(strconv.FormatInt(object.ID, 10)), nil
			}
		default:
			continue
		}
		if data[field.Name], err = replacePaths(value, field.Localized, lookup); err != nil {
			return err
		}
	}
	return nil
}

func replacePaths(value any, localized bool, lookup func(string) (any, error)) (any, error) {
	switch typed := value.(type) {
	case string:
		if strings.HasPrefix(typed, "/") {
			return lookup(typed)
		}
	case []any:
		result := make([]any, len(typed))
		for i, item := range typed {
			resolved, err := replacePaths(item, false, lookup)
			if err != nil {
				return nil, err
			}
			result[i] = resolved
		}
		return result, nil
	case map[string]any:
		if !localized {
			return value, nil
		}
		result := maps.Clone(typed)
		for language, item := range typed {
			resolved, err := replacePaths(item, false, lookup)
			if err != nil {
				return nil, err
			}
			result[language] = resolved
		}
		return result, nil
	}
	return value, nil
}
