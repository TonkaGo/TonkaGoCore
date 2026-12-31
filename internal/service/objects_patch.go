package service

// Patcher (editor-style): partial updates of single object fields
// without resending the whole data set — the patch merges into the
// current working state, runs the full class validation and writes a
// version (same path as a complete save, nothing bypasses versioning).

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/events"
	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
)

// Patch merges the given field patches into the object's working state
// and saves it (kind save). Localized fields accept the same shape the
// studio uses ({"title": {"de": "…"}}) — the merge is per field name,
// nested language values are replaced as a whole.
func (s *ObjectService) Patch(ctx context.Context, access core.UserAccess, userID int64, objectID int64, patches map[string]any, baseVersion int) (core.ObjectVersionResult, error) {
	object, class, err := s.mustObjectWithClass(ctx, objectID)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightSave); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.InheritParent {
		if !s.inheritanceWritesEnabled {
			return core.ObjectVersionResult{}, fmt.Errorf("%w: Object inheritance is not available yet", core.ErrConflict)
		}
		return s.patchInheritedObject(ctx, access, userID, objectID, patches, baseVersion)
	}
	if err := requireSupportedObjectWrite(object); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.Locked {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: The object is write-protected", core.ErrConflict)
	}
	if len(patches) == 0 {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: Patch is empty", core.ErrInvalid)
	}

	// Base: the working state (latest version snapshot or live data);
	// UseNumber keeps the project-wide integer/float convention.
	working, err := s.workingState(ctx, object)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	var data map[string]any
	decoder := json.NewDecoder(bytes.NewReader(working))
	decoder.UseNumber()
	if err := decoder.Decode(&data); err != nil {
		return core.ObjectVersionResult{}, fmt.Errorf("working state: %w", err)
	}
	if data == nil {
		data = map[string]any{}
	}
	dropRemovedFields(*class, data)
	if lockedFieldsApply(ctx, access) {
		for _, definition := range class.Fields {
			if value, patched := patches[definition.Name]; patched && definition.StudioLocked() && !sameJSON(data[definition.Name], value) {
				return core.ObjectVersionResult{}, fmt.Errorf("%w: Field %s is locked and can only be changed in admin mode", core.ErrInvalid, definition.Name)
			}
		}
	}
	for field, value := range patches {
		data[field] = value
	}

	// Referenz-CMS patcher default: a patch without explicit base_version
	// targets the newest version (no optimistic conflict); the studio
	// sends base_version when it wants the check.
	if baseVersion <= 0 {
		baseVersion = -1
	}
	command, err := s.prepareCommand(ctx, access, *class, data, core.ObjectVersionCommand{
		UserID:      userID,
		ObjectID:    object.ID,
		Kind:        versioning.KindSave,
		BaseVersion: baseVersion,
	})
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionSave, object.ID, object.Path, userID); err != nil {
		return core.ObjectVersionResult{}, err
	}
	previous := s.dataBeforeSave(ctx, object)
	result, err := s.objects.SaveVersion(ctx, command)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if _, err := s.versions.DeleteDraft(ctx, core.ElementObject, object.ID, userID); err != nil {
		return core.ObjectVersionResult{}, err
	}
	s.emitEvent(events.Event{Type: events.TypeObjectSaved, Kind: events.KindObject, ID: object.ID})
	runHookAfterData(s.hooks, ctx, core.ElementKindObject, hooks.ActionSave, object.ID, object.Path, userID, changedSince(previous, data))
	return result, nil
}
