package service

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
)

// PermissionObjectsAdminMode lets a user change locked ("not editable")
// class fields in the studio's admin mode.
const PermissionObjectsAdminMode = "objects.admin_mode"

type studioWriteKey struct{}

type studioWrite struct{ adminMode bool }

// WithStudioWrite marks a context as a studio request: locked class
// fields are protected unless the user asked for admin mode and holds
// the permission. Code (bundles, controllers) writes without the mark
// and is never restricted.
func WithStudioWrite(ctx context.Context, adminMode bool) context.Context {
	return context.WithValue(ctx, studioWriteKey{}, studioWrite{adminMode: adminMode})
}

// lockedFieldsApply reports whether the locked-field guard is active.
func lockedFieldsApply(ctx context.Context, access core.UserAccess) bool {
	mark, ok := ctx.Value(studioWriteKey{}).(studioWrite)
	if !ok {
		return false
	}
	return !mark.adminMode || !access.HasPermission(PermissionObjectsAdminMode)
}

// sameJSON compares two stored values independent of number types.
func sameJSON(left, right any) bool {
	normalize := func(value any) any {
		encoded, err := json.Marshal(value)
		if err != nil {
			return value
		}
		var decoded any
		if err := json.Unmarshal(encoded, &decoded); err != nil {
			return value
		}
		return decoded
	}
	return reflect.DeepEqual(normalize(left), normalize(right))
}

// protectLockedFields keeps locked fields at their stored value: a
// missing field is restored, a changed one is refused. existing may be nil
// (new object): locked fields must then stay empty.
func protectLockedFields(ctx context.Context, access core.UserAccess, class fields.ClassDefinition, existing, data map[string]any) error {
	if !lockedFieldsApply(ctx, access) {
		return nil
	}
	for _, field := range class.Fields {
		if !field.StudioLocked() {
			continue
		}
		stored, hadStored := existing[field.Name]
		incoming, hasIncoming := data[field.Name]
		switch {
		case !hasIncoming:
			if hadStored {
				data[field.Name] = stored
			}
		case !hadStored && isEmptyValue(incoming):
		case hadStored && sameJSON(stored, incoming):
		default:
			return fmt.Errorf("%w: Field %s is locked and can only be changed in admin mode", core.ErrInvalid, field.Name)
		}
	}
	return nil
}

// storedObjectData decodes the working state of an object.
func (s *ObjectService) storedObjectData(ctx context.Context, object *core.Object) (map[string]any, error) {
	raw, err := s.workingState(ctx, object)
	if err != nil {
		return nil, err
	}
	var data map[string]any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &data); err != nil {
			return nil, fmt.Errorf("working state: %w", err)
		}
	}
	return data, nil
}
