package bundlehost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

var (
	_ bundle.SchemaHost       = (*Host)(nil)
	_ bundle.DocumentLinkHost = (*Host)(nil)
	_ bundle.TranslationHost  = (*Host)(nil)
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
		} else if err == nil && existing.SourceClassKey == "" {
			var options json.RawMessage
			var changed bool
			if options, changed, err = addMissingOptions(existing.Options, entry.Options); err == nil && changed {
				_, err = h.options.Update(ctx, caller, entry.Key, existing.Title, existing.GroupName, existing.AdminOnly, options, "", "", nil)
			}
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
	known := map[string]int{}
	count := len(fields)
	extended := false
	for i, field := range append(slices.Clone(fields), addition.Fields...) {
		var named struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(field, &named); err != nil {
			return nil, false, err
		}
		index, found := known[named.Name]
		switch {
		case !found && i >= count:
			known[named.Name] = len(fields)
			fields = append(fields, field)
		case !found:
			known[named.Name] = i
		case i >= count:
			merged, changed, err := addFieldOptions(fields[index], field)
			if err != nil {
				return nil, false, err
			}
			fields[index], extended = merged, extended || changed
		}
	}
	_, decided := definition["allow_inheritance"]
	inherit := !decided && len(addition.AllowInheritance) > 0
	if len(fields) == count && !inherit && !extended {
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
	if err := addToLayout(definition, fields[count:]); err != nil {
		return nil, false, err
	}
	merged, err := json.Marshal(definition)
	return merged, true, err
}

// addToLayout appends new fields to the layout of a class, if it has one. A
// layout has to name every field.
func addToLayout(definition map[string]json.RawMessage, added []json.RawMessage) error {
	raw, ok := definition["layout"]
	if !ok || len(added) == 0 {
		return nil
	}
	var layout []json.RawMessage
	if err := json.Unmarshal(raw, &layout); err != nil {
		return err
	}
	for _, field := range added {
		var named struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(field, &named); err != nil {
			return err
		}
		node, err := json.Marshal(map[string]string{"type": "field", "field": named.Name})
		if err != nil {
			return err
		}
		layout = append(layout, node)
	}
	raw, err := json.Marshal(layout)
	definition["layout"] = raw
	return err
}

// addFieldOptions gives a stored select field the options it lacks.
func addFieldOptions(stored, wanted json.RawMessage) (json.RawMessage, bool, error) {
	var field, addition map[string]json.RawMessage
	if err := errors.Join(json.Unmarshal(stored, &field), json.Unmarshal(wanted, &addition)); err != nil {
		return nil, false, err
	}
	if len(field["options"]) == 0 || len(addition["options"]) == 0 || string(field["type"]) != string(addition["type"]) {
		return stored, false, nil
	}
	options, changed, err := addMissingOptions(field["options"], addition["options"])
	if err != nil || !changed {
		return stored, false, err
	}
	field["options"] = options
	merged, err := json.Marshal(field)
	return merged, true, err
}

// addMissingOptions appends the options whose value is not in the list.
// An option is a text or an object with "value".
func addMissingOptions(stored, wanted json.RawMessage) (json.RawMessage, bool, error) {
	var options, additions []json.RawMessage
	if err := errors.Join(json.Unmarshal(stored, &options), json.Unmarshal(wanted, &additions)); err != nil {
		return nil, false, err
	}
	value := func(option json.RawMessage) string {
		var named struct {
			Value string `json:"value"`
		}
		var text string
		if json.Unmarshal(option, &text) == nil {
			return text
		}
		_ = json.Unmarshal(option, &named)
		return named.Value
	}
	count := len(options)
	for _, option := range additions {
		if !slices.ContainsFunc(options, func(known json.RawMessage) bool { return value(known) == value(option) }) {
			options = append(options, option)
		}
	}
	if len(options) == count {
		return stored, false, nil
	}
	merged, err := json.Marshal(options)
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

// RegisterTranslations implements bundle.TranslationHost. The domain is
// always the bundle key, so a bundle cannot fill the texts of others.
func (h *Host) RegisterTranslations(ctx context.Context, access bundle.Access, texts []string) error {
	if !access.IsSystem() && access.UserID() == 0 {
		return bundle.ErrNoAccess
	}
	if h.settings == nil || h.languages == nil {
		return core.ErrNotFound
	}
	if h.key == "" || h.key == "messages" || h.key == "studio" {
		return fmt.Errorf("bundle key %q is no translation domain", h.key)
	}
	languages, err := h.languages.List(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(languages, func(l core.Language) bool { return l.IsDefault })
	if i < 0 {
		return errors.New("no default language")
	}
	seen := map[string]bool{"": true}
	for _, text := range texts {
		if text = strings.TrimSpace(text); seen[text] {
			continue
		}
		seen[text] = true
		if err := h.settings.RecordTranslation(ctx, h.key, text, languages[i].Code); err != nil {
			return fmt.Errorf("register translation: %w", err)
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
