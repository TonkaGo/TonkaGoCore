package bundlehost

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

var (
	_ bundle.SchemaHost       = (*Host)(nil)
	_ bundle.DocumentLinkHost = (*Host)(nil)
)

// InstallSchema implements bundle.SchemaHost. Field collections and select
// lists come first: class fields refer to them.
func (h *Host) InstallSchema(ctx context.Context, access bundle.Access, schema bundle.Schema) (writeErr error) {
	ctx = h.writeContext(ctx, access, "InstallSchema")
	defer h.deniedWrite(ctx, &writeErr)
	h.system(access, "InstallSchema", 0)
	caller := h.toCoreAccess(access)
	if !caller.HasPermission(service.PermissionClassesManage) {
		return core.ErrForbidden
	}
	for _, entry := range schema.FieldCollections {
		existing, err := h.collections.Get(ctx, caller, entry.Key)
		if err != nil {
			return fmt.Errorf("field collection %s: %w", entry.Key, err)
		}
		if existing == nil {
			_, err = h.collections.Create(ctx, caller, entry.Key, entry.Title, entry.GroupName, "", entry.Fields)
		} else if fields, changed, mergeErr := addMissingFields(existing.Fields, entry.Fields); mergeErr != nil {
			err = mergeErr
		} else if changed {
			_, err = h.collections.Update(ctx, caller, entry.Key, existing.Title, existing.GroupName, existing.Icon, fields)
		}
		if err != nil {
			return fmt.Errorf("field collection %s: %w", entry.Key, err)
		}
	}
	for _, entry := range schema.SelectOptions {
		existing, err := h.options.Get(ctx, caller, entry.Key)
		if err == nil && existing == nil {
			_, err = h.options.Create(ctx, caller, entry.Key, entry.Title, entry.GroupName, false, entry.Options, "", "", nil)
		}
		if err != nil {
			return fmt.Errorf("select list %s: %w", entry.Key, err)
		}
	}
	for _, entry := range schema.Classes {
		if err := h.installClass(ctx, caller, entry); err != nil {
			return fmt.Errorf("class %s: %w", entry.Key, err)
		}
	}
	return nil
}

func (h *Host) installClass(ctx context.Context, caller core.UserAccess, entry bundle.SchemaClass) error {
	existing, err := h.classes.ByKey(ctx, entry.Key)
	if err != nil {
		return err
	}
	if existing != nil {
		definition, changed, err := addMissingFields(existing.Definition, entry.Definition)
		if err != nil || !changed {
			return err
		}
		_, err = h.classes.Update(ctx, caller, existing.ID, definition, false)
		return err
	}
	created, err := h.classes.Create(ctx, caller, entry.Key, entry.Name, entry.Definition)
	if err != nil {
		return err
	}
	if entry.GroupName != "" {
		if _, err := h.classes.UpdateIdentity(ctx, caller, created.ID, entry.Name, entry.GroupName); err != nil {
			return err
		}
	}
	if entry.Icon != "" {
		_, err = h.classes.SetIcon(ctx, caller, created.ID, entry.Icon)
	}
	return err
}

// addMissingFields appends the top-level fields of wanted that stored does
// not have. It also takes over allow_inheritance when stored says nothing
// about it; everything else of stored stays.
func addMissingFields(stored, wanted json.RawMessage) (json.RawMessage, bool, error) {
	var definition map[string]json.RawMessage
	if err := json.Unmarshal(stored, &definition); err != nil {
		return nil, false, err
	}
	var addition struct {
		AllowInheritance json.RawMessage   `json:"allow_inheritance"`
		Fields           []json.RawMessage `json:"fields"`
	}
	if err := json.Unmarshal(wanted, &addition); err != nil {
		return nil, false, err
	}
	var fields []json.RawMessage
	if raw, ok := definition["fields"]; ok {
		if err := json.Unmarshal(raw, &fields); err != nil {
			return nil, false, err
		}
	}
	known := map[string]bool{}
	count := len(fields)
	for i, field := range append(slices.Clone(fields), addition.Fields...) {
		var named struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(field, &named); err != nil {
			return nil, false, err
		}
		if i >= count && !known[named.Name] {
			fields = append(fields, field)
		}
		known[named.Name] = true
	}
	_, decided := definition["allow_inheritance"]
	inherit := !decided && len(addition.AllowInheritance) > 0
	if len(fields) == count && !inherit {
		return stored, false, nil
	}
	if inherit {
		definition["allow_inheritance"] = addition.AllowInheritance
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		return nil, false, err
	}
	definition["fields"] = raw
	merged, err := json.Marshal(definition)
	return merged, true, err
}

// RemoveSchema implements bundle.SchemaHost.
func (h *Host) RemoveSchema(ctx context.Context, access bundle.Access, schema bundle.Schema) (writeErr error) {
	ctx = h.writeContext(ctx, access, "RemoveSchema")
	defer h.deniedWrite(ctx, &writeErr)
	h.system(access, "RemoveSchema", 0)
	caller := h.toCoreAccess(access)
	if !caller.HasPermission(service.PermissionClassesManage) {
		return core.ErrForbidden
	}
	for _, entry := range schema.Classes {
		class, err := h.classes.ByKey(ctx, entry.Key)
		if err == nil && class != nil {
			err = h.classes.Delete(ctx, caller, class.ID)
		}
		if err != nil {
			return fmt.Errorf("class %s: %w", entry.Key, err)
		}
	}
	for _, entry := range schema.SelectOptions {
		existing, err := h.options.Get(ctx, caller, entry.Key)
		if err == nil && existing != nil {
			err = h.options.Delete(ctx, caller, entry.Key)
		}
		if err != nil {
			return fmt.Errorf("select list %s: %w", entry.Key, err)
		}
	}
	for _, entry := range schema.FieldCollections {
		existing, err := h.collections.Get(ctx, caller, entry.Key)
		if err == nil && existing != nil {
			err = h.collections.Delete(ctx, caller, entry.Key)
		}
		if err != nil {
			return fmt.Errorf("field collection %s: %w", entry.Key, err)
		}
	}
	return nil
}

// LinkTranslation implements bundle.DocumentLinkHost.
func (h *Host) LinkTranslation(ctx context.Context, access bundle.Access, sourceID, targetID int64) (writeErr error) {
	ctx = h.writeContext(ctx, access, "LinkTranslation")
	defer h.deniedWrite(ctx, &writeErr)
	if h.documents == nil {
		return core.ErrNotFound
	}
	h.system(access, "LinkTranslation", sourceID)
	return h.documents.LinkTranslation(ctx, h.toCoreAccess(access), sourceID, targetID)
}
