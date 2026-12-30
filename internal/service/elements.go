package service

// ElementExtrasService implements the shared element extras (editor
// style): properties with predefined definitions and tree inheritance,
// tags with a tag tree, and notes — one implementation for documents,
// assets and objects. Per-element rights follow the element path, so
// there is no separate permission model (ARCHITECTURE.md §5.8).

import (
	"context"
	"fmt"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// ElementExtrasStore is the persistence the service needs.
type ElementExtrasStore interface {
	ListPredefined(ctx context.Context) ([]core.PredefinedProperty, error)
	GetPredefined(ctx context.Context, id int64) (*core.PredefinedProperty, error)
	InsertPredefined(ctx context.Context, definition core.PredefinedProperty) (core.PredefinedProperty, error)
	UpdatePredefined(ctx context.Context, definition core.PredefinedProperty) (core.PredefinedProperty, error)
	DeletePredefined(ctx context.Context, id int64) error
	ListOwnProperties(ctx context.Context, kind string, id int64) ([]core.ElementProperty, error)
	UpsertProperty(ctx context.Context, kind string, id int64, property core.ElementProperty) error
	DeleteProperty(ctx context.Context, kind string, id int64, key string) error
	Ancestors(ctx context.Context, kind string, id int64) ([]core.ElementAncestor, error)
	ListTags(ctx context.Context) ([]core.Tag, error)
	GetTag(ctx context.Context, id int64) (*core.Tag, error)
	InsertTag(ctx context.Context, tag core.NewTag) (core.Tag, error)
	UpdateTag(ctx context.Context, id int64, tag core.NewTag) (core.Tag, error)
	DeleteTag(ctx context.Context, id int64) error
	ListElementTags(ctx context.Context, kind string, id int64) ([]core.Tag, error)
	AssignTag(ctx context.Context, kind string, id int64, tagID int64) error
	UnassignTag(ctx context.Context, kind string, id int64, tagID int64) error
	ListElementNotes(ctx context.Context, kind string, id int64) ([]core.ElementNote, error)
	ListRecentNotes(ctx context.Context, limit int) ([]core.ElementNote, error)
	InsertNote(ctx context.Context, kind string, id int64, note core.NewElementNote, userID *int64) (core.ElementNote, error)
	DeleteNote(ctx context.Context, kind string, id int64, noteID int64) error
	CleanupElement(ctx context.Context, kind string, id int64) error

	ElementDescendants(ctx context.Context, kind string, parentID int64) ([]core.ElementDescendant, error)
}

// propertyRelationValidator checks relation property targets (the id
// exists in the right tree); empty data is always valid.
type propertyRelationValidator func(ctx context.Context, access core.UserAccess, propertyType, data string) error

// ElementExtrasService provides the extras use cases.
type ElementExtrasService struct {
	store    ElementExtrasStore
	validate propertyRelationValidator
}

// NewElementExtrasService wires the service. validate may be nil
// (relation ids are then only syntax-checked).
func NewElementExtrasService(store ElementExtrasStore, validate propertyRelationValidator) *ElementExtrasService {
	return &ElementExtrasService{store: store, validate: validate}
}

// --- predefined properties (Verwaltung, settings.manage) ---

// ListPredefined returns all predefined property definitions.
func (s *ElementExtrasService) ListPredefined(ctx context.Context, access core.UserAccess) ([]core.PredefinedProperty, error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return nil, core.ErrForbidden
	}
	return s.store.ListPredefined(ctx)
}

// ListPredefinedForElement returns the predefined definitions offered
// for one element (editor-style "add defined property" picker): the
// caller needs view right on the element path, definitions with an
// empty element_types list are offered for every kind.
func (s *ElementExtrasService) ListPredefinedForElement(ctx context.Context, access core.UserAccess, kind string, path string) ([]core.PredefinedProperty, error) {
	if err := requireRight(access, elementCoreKind(kind), path, core.RightView); err != nil {
		return nil, err
	}
	definitions, err := s.store.ListPredefined(ctx)
	if err != nil {
		return nil, err
	}
	offered := make([]core.PredefinedProperty, 0, len(definitions))
	for _, definition := range definitions {
		if len(definition.ElementTypes) == 0 {
			offered = append(offered, definition)
			continue
		}
		for _, offeredKind := range definition.ElementTypes {
			if offeredKind == kind {
				offered = append(offered, definition)
				break
			}
		}
	}
	return offered, nil
}

// CreatePredefined validates and stores a definition.
func (s *ElementExtrasService) CreatePredefined(ctx context.Context, access core.UserAccess, definition core.NewPredefinedProperty) (core.PredefinedProperty, error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.PredefinedProperty{}, core.ErrForbidden
	}
	normalized, err := s.validatePredefined(definition)
	if err != nil {
		return core.PredefinedProperty{}, err
	}
	created, err := s.store.InsertPredefined(ctx, normalized)
	if err != nil {
		return core.PredefinedProperty{}, fmt.Errorf("create predefined property: %w", err)
	}
	return created, nil
}

// UpdatePredefined replaces a definition.
func (s *ElementExtrasService) UpdatePredefined(ctx context.Context, access core.UserAccess, id int64, definition core.NewPredefinedProperty) (core.PredefinedProperty, error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.PredefinedProperty{}, core.ErrForbidden
	}
	existing, err := s.store.GetPredefined(ctx, id)
	if err != nil {
		return core.PredefinedProperty{}, err
	}
	if existing == nil {
		return core.PredefinedProperty{}, core.ErrNotFound
	}
	normalized, err := s.validatePredefined(definition)
	if err != nil {
		return core.PredefinedProperty{}, err
	}
	normalized.ID = id
	updated, err := s.store.UpdatePredefined(ctx, normalized)
	if err != nil {
		return core.PredefinedProperty{}, fmt.Errorf("update predefined property: %w", err)
	}
	return updated, nil
}

// DeletePredefined removes a definition; the per-element values stay
// (they are standalone copies).
func (s *ElementExtrasService) DeletePredefined(ctx context.Context, access core.UserAccess, id int64) error {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.ErrForbidden
	}
	return s.store.DeletePredefined(ctx, id)
}

// sanitizePropertyKey normalizes a property key to a code-safe
// identifier readable from templates: lowercase ASCII letters,
// digits and underscores, umlauts transliterated (ä→ae, ö→oe,
// ü→ue, ß→ss, à-ÿ stripped to base letters), every other run
// (spaces, dashes, dots) collapsed to a single underscore, leading
// digits prefixed. Returns "" when nothing usable remains.
func sanitizePropertyKey(raw string) string {
	var b strings.Builder
	lastUnderscore := true // also trims leading separators/digits handled below
	for _, r := range raw {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastUnderscore = false
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r - 'A' + 'a')
			lastUnderscore = false
		case r == 'ä' || r == 'Ä':
			b.WriteString("ae")
			lastUnderscore = false
		case r == 'ö' || r == 'Ö':
			b.WriteString("oe")
			lastUnderscore = false
		case r == 'ü' || r == 'Ü':
			b.WriteString("ue")
			lastUnderscore = false
		case r == 'ß':
			b.WriteString("ss")
			lastUnderscore = false
		case r >= 0xC0 && r <= 0xFF && r != 0xD7 && r != 0xF7:
			// Latin-1 letters À-ÿ (except × ÷): rough base-letter fold.
			if r >= 'A' && r <= 'Z' {
				b.WriteByte(byte(r - 'A' + 'a'))
			} else if r >= 'a' && r <= 'z' {
				b.WriteByte(byte(r))
			} else if r >= 0xC0 && r <= 0xC5 {
				b.WriteByte('a')
			} else if r >= 0xC8 && r <= 0xCB {
				b.WriteByte('e')
			} else if r >= 0xCC && r <= 0xCF {
				b.WriteByte('i')
			} else if r >= 0xD2 && r <= 0xD6 {
				b.WriteByte('o')
			} else if r >= 0xD9 && r <= 0xDC {
				b.WriteByte('u')
			} else if r >= 0xE0 && r <= 0xE5 {
				b.WriteByte('a')
			} else if r >= 0xE8 && r <= 0xEB {
				b.WriteByte('e')
			} else if r >= 0xEC && r <= 0xEF {
				b.WriteByte('i')
			} else if r == 0xF1 {
				b.WriteByte('n')
			} else if r >= 0xF2 && r <= 0xF6 {
				b.WriteByte('o')
			} else if r >= 0xF9 && r <= 0xFC {
				b.WriteByte('u')
			} else {
				continue
			}
			lastUnderscore = false
		case r == '_' || r == '-' || r == ' ' || r == '.' || r == '\t':
			if !lastUnderscore {
				b.WriteByte('_')
				lastUnderscore = true
			}
		default:
			if !lastUnderscore {
				b.WriteByte('_')
				lastUnderscore = true
			}
		}
	}
	key := strings.Trim(b.String(), "_")
	if key != "" && key[0] >= '0' && key[0] <= '9' {
		key = "key_" + key
	}
	if len(key) > 255 {
		key = key[:255]
	}
	return key
}

// validPropertyKey reports whether key is already code-clean (the
// shape sanitizePropertyKey produces without leading-digit prefix).
func validPropertyKey(key string) bool {
	if key == "" || len(key) > 255 {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' {
			return false
		}
	}
	return key[0] < '0' || key[0] > '9'
}

func (s *ElementExtrasService) validatePredefined(definition core.NewPredefinedProperty) (core.PredefinedProperty, error) {
	name := strings.TrimSpace(definition.Name)
	key := sanitizePropertyKey(definition.Key)
	if name == "" {
		return core.PredefinedProperty{}, &ValidationError{Message: "Name is missing.", Fields: map[string][]string{"name": {"required"}}}
	}
	if key == "" {
		return core.PredefinedProperty{}, &ValidationError{Message: "Invalid property key: only letters, numbers and underscores are allowed (cleaned up automatically).", Fields: map[string][]string{"key": {definition.Key}}}
	}
	if !core.ValidPropertyType(definition.Type) {
		return core.PredefinedProperty{}, &ValidationError{Message: "Unknown property type.", Fields: map[string][]string{"type": {definition.Type}}}
	}
	if err := core.ValidatePropertyData(definition.Type, definition.Data); err != nil {
		return core.PredefinedProperty{}, &ValidationError{Message: stripSentinelPrefix(err), Fields: map[string][]string{"data": {definition.Data}}}
	}
	kinds := make([]string, 0, len(definition.ElementTypes))
	for _, kind := range definition.ElementTypes {
		if !core.ValidElementKind(kind) {
			return core.PredefinedProperty{}, &ValidationError{Message: "Unknown element type.", Fields: map[string][]string{"element_types": {kind}}}
		}
		kinds = append(kinds, kind)
	}
	return core.PredefinedProperty{
		Name:         name,
		Key:          key,
		Type:         definition.Type,
		Data:         definition.Data,
		Description:  definition.Description,
		Inheritable:  definition.Inheritable,
		ElementTypes: kinds,
	}, nil
}

// --- element properties (path carries the rights of the element) ---

// ListProperties returns the resolved properties: own properties plus
// inheritable ones from ancestors (nearest ancestor wins). Inherited
// entries carry the source path and are read-only.
func (s *ElementExtrasService) ListProperties(ctx context.Context, access core.UserAccess, kind string, id int64, path string) ([]core.ElementProperty, error) {
	if err := requireRight(access, elementCoreKind(kind), path, core.RightView); err != nil {
		return nil, err
	}
	own, err := s.store.ListOwnProperties(ctx, kind, id)
	if err != nil {
		return nil, err
	}
	resolved := make([]core.ElementProperty, 0, len(own))
	seen := map[string]struct{}{}
	for _, property := range own {
		resolved = append(resolved, property)
		seen[property.Key] = struct{}{}
	}
	ancestors, err := s.store.Ancestors(ctx, kind, id)
	if err != nil {
		return nil, err
	}
	for _, ancestor := range ancestors {
		// An ancestor the caller cannot view must not leak its property
		// keys, values or path through inheritance. Admin and public
		// rendering pass Allows, so cascading there is unaffected.
		if !access.Allows(elementCoreKind(kind), ancestor.Path, core.RightView) {
			continue
		}
		parentProps, err := s.store.ListOwnProperties(ctx, kind, ancestor.ID)
		if err != nil {
			return nil, err
		}
		for _, property := range parentProps {
			if !property.Inheritable {
				continue
			}
			if _, exists := seen[property.Key]; exists {
				continue
			}
			property.Inherited = true
			property.SourcePath = ancestor.Path
			resolved = append(resolved, property)
			seen[property.Key] = struct{}{}
		}
	}
	return resolved, nil
}

// SetProperty stores or replaces one own property; relation targets
// are validated against the stores.
func (s *ElementExtrasService) SetProperty(ctx context.Context, access core.UserAccess, kind string, id int64, path string, property core.ElementProperty) error {
	if err := requireRight(access, elementCoreKind(kind), path, core.RightSave); err != nil {
		return err
	}
	if strings.TrimSpace(property.Key) == "" {
		return &ValidationError{Message: "Property key is missing.", Fields: map[string][]string{"key": {"required"}}}
	}
	if !validPropertyKey(property.Key) {
		return &ValidationError{Message: "Property key must be code-safe (lower case letters, digits, underscores; no spaces or umlauts).", Fields: map[string][]string{"key": {property.Key}}}
	}
	if !core.ValidPropertyType(property.Type) {
		return &ValidationError{Message: "Unknown property type.", Fields: map[string][]string{"type": {property.Type}}}
	}
	if err := core.ValidatePropertyData(property.Type, property.Data); err != nil {
		return &ValidationError{Message: stripSentinelPrefix(err), Fields: map[string][]string{"data": {property.Data}}}
	}
	if s.validate != nil && property.Data != "" {
		if err := s.validate(ctx, access, property.Type, property.Data); err != nil {
			return err
		}
	}
	return s.store.UpsertProperty(ctx, kind, id, property)
}

// DeleteProperty removes one own property.
func (s *ElementExtrasService) DeleteProperty(ctx context.Context, access core.UserAccess, kind string, id int64, path string, key string) error {
	if err := requireRight(access, elementCoreKind(kind), path, core.RightSave); err != nil {
		return err
	}
	return s.store.DeleteProperty(ctx, kind, id, key)
}

// --- tags ---

// ListTags returns the flat tag list (the studio builds the tree).
func (s *ElementExtrasService) ListTags(ctx context.Context, access core.UserAccess) ([]core.Tag, error) {
	if !access.IsAdmin {
		return nil, core.ErrForbidden
	}
	return s.store.ListTags(ctx)
}

// CreateTag stores a tag; the parent must exist when given.
func (s *ElementExtrasService) CreateTag(ctx context.Context, access core.UserAccess, tag core.NewTag) (core.Tag, error) {
	if !access.IsAdmin {
		return core.Tag{}, core.ErrForbidden
	}
	name := strings.TrimSpace(tag.Name)
	if name == "" {
		return core.Tag{}, &ValidationError{Message: "Tag name missing.", Fields: map[string][]string{"name": {"required"}}}
	}
	tag.Name = name
	if tag.ParentID != nil {
		parent, err := s.store.GetTag(ctx, *tag.ParentID)
		if err != nil {
			return core.Tag{}, err
		}
		if parent == nil {
			return core.Tag{}, fmt.Errorf("%w: parent tag not found", core.ErrNotFound)
		}
	}
	created, err := s.store.InsertTag(ctx, tag)
	if err != nil {
		return core.Tag{}, fmt.Errorf("create tag: %w", err)
	}
	return created, nil
}

// UpdateTag renames/moves a tag; cycles are refused.
func (s *ElementExtrasService) UpdateTag(ctx context.Context, access core.UserAccess, id int64, tag core.NewTag) (core.Tag, error) {
	if !access.IsAdmin {
		return core.Tag{}, core.ErrForbidden
	}
	name := strings.TrimSpace(tag.Name)
	if name == "" {
		return core.Tag{}, &ValidationError{Message: "Tag name missing.", Fields: map[string][]string{"name": {"required"}}}
	}
	if tag.ParentID != nil {
		if *tag.ParentID == id {
			return core.Tag{}, fmt.Errorf("%w: a tag cannot be placed under itself", core.ErrConflict)
		}
		parent, err := s.store.GetTag(ctx, *tag.ParentID)
		if err != nil {
			return core.Tag{}, err
		}
		if parent == nil {
			return core.Tag{}, fmt.Errorf("%w: parent tag not found", core.ErrNotFound)
		}
		// Cycle: walk up from the new parent; the tag must not appear.
		ancestor := parent
		for range 32 {
			if ancestor.ID == id {
				return core.Tag{}, fmt.Errorf("%w: Target is within its own subtree", core.ErrConflict)
			}
			if ancestor.ParentID == nil {
				break
			}
			next, err := s.store.GetTag(ctx, *ancestor.ParentID)
			if err != nil {
				return core.Tag{}, err
			}
			if next == nil {
				break
			}
			ancestor = next
		}
	}
	updated, err := s.store.UpdateTag(ctx, id, core.NewTag{Name: name, ParentID: tag.ParentID})
	if err != nil {
		return core.Tag{}, fmt.Errorf("update tag: %w", err)
	}
	return updated, nil
}

// DeleteTag removes a tag and its assignments (assignments cascade).
func (s *ElementExtrasService) DeleteTag(ctx context.Context, access core.UserAccess, id int64) error {
	if !access.IsAdmin {
		return core.ErrForbidden
	}
	return s.store.DeleteTag(ctx, id)
}

// ListElementTags returns the tags of an element.
func (s *ElementExtrasService) ListElementTags(ctx context.Context, access core.UserAccess, kind string, id int64, path string) ([]core.Tag, error) {
	if err := requireRight(access, elementCoreKind(kind), path, core.RightView); err != nil {
		return nil, err
	}
	return s.store.ListElementTags(ctx, kind, id)
}

// AssignTag links a tag; both must exist.
func (s *ElementExtrasService) AssignTag(ctx context.Context, access core.UserAccess, kind string, id int64, path string, tagID int64) error {
	if err := requireRight(access, elementCoreKind(kind), path, core.RightSave); err != nil {
		return err
	}
	tag, err := s.store.GetTag(ctx, tagID)
	if err != nil {
		return err
	}
	if tag == nil {
		return fmt.Errorf("%w: Tag not found", core.ErrNotFound)
	}
	if err := s.store.AssignTag(ctx, kind, id, tagID); err != nil {
		return fmt.Errorf("assign tag: %w", err)
	}
	return nil
}

// AssignTagsToChildren assigns the given tags to every descendant
// of the element (Editor "Tags auf Kinder anwenden"); returns
// how many descendant links were created/ensured.
func (s *ElementExtrasService) AssignTagsToChildren(ctx context.Context, access core.UserAccess, kind string, id int64, path string, tagIDs []int64) (int, error) {
	if err := requireRight(access, elementCoreKind(kind), path, core.RightSave); err != nil {
		return 0, err
	}
	descendants, err := s.store.ElementDescendants(ctx, kind, id)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, descendant := range descendants {
		// Propagation must not write to descendants outside the
		// caller's save rights (grants are longest-prefix).
		if err := requireRight(access, elementCoreKind(kind), descendant.Path, core.RightSave); err != nil {
			continue
		}
		for _, tagID := range tagIDs {
			if err := s.store.AssignTag(ctx, kind, descendant.ID, tagID); err != nil {
				return count, fmt.Errorf("assign tag to child: %w", err)
			}
			count++
		}
	}
	return count, nil
}

// UnassignTag removes the link.
func (s *ElementExtrasService) UnassignTag(ctx context.Context, access core.UserAccess, kind string, id int64, path string, tagID int64) error {
	if err := requireRight(access, elementCoreKind(kind), path, core.RightSave); err != nil {
		return err
	}
	return s.store.UnassignTag(ctx, kind, id, tagID)
}

// --- notes ---

// ListElementNotes returns the notes of an element.
func (s *ElementExtrasService) ListElementNotes(ctx context.Context, access core.UserAccess, kind string, id int64, path string) ([]core.ElementNote, error) {
	if err := requireRight(access, elementCoreKind(kind), path, core.RightView); err != nil {
		return nil, err
	}
	return s.store.ListElementNotes(ctx, kind, id)
}

// NoteOverviewLimit caps how many recent notes the overview scans.
const NoteOverviewLimit = 2000

// ListNotesOverview returns the newest notes across all elements that
// the user may view (view right on the element path). resolvePath maps
// an element to its path; elements that no longer exist are skipped.
// Results are newest first.
func (s *ElementExtrasService) ListNotesOverview(ctx context.Context, access core.UserAccess, resolvePath func(kind string, id int64) (string, bool)) ([]core.ElementNoteEntry, error) {
	notes, err := s.store.ListRecentNotes(ctx, NoteOverviewLimit)
	if err != nil {
		return nil, fmt.Errorf("list notes overview: %w", err)
	}
	type element struct {
		kind string
		id   int64
	}
	paths := map[element]*string{}
	result := make([]core.ElementNoteEntry, 0, len(notes))
	for _, note := range notes {
		key := element{note.ElementKind, note.ElementID}
		cached, seen := paths[key]
		if !seen {
			if path, ok := resolvePath(note.ElementKind, note.ElementID); ok {
				cached = &path
			}
			paths[key] = cached
		}
		if cached == nil || !access.Allows(elementCoreKind(note.ElementKind), *cached, core.RightView) {
			continue
		}
		result = append(result, core.ElementNoteEntry{ElementNote: note, Path: *cached})
	}
	return result, nil
}

// AddNote stores a note authored by the session user.
func (s *ElementExtrasService) AddNote(ctx context.Context, access core.UserAccess, userID int64, kind string, id int64, path string, note core.NewElementNote) (core.ElementNote, error) {
	if err := requireRight(access, elementCoreKind(kind), path, core.RightSave); err != nil {
		return core.ElementNote{}, err
	}
	noteType := strings.TrimSpace(note.Type)
	if noteType == "" {
		noteType = "notice"
	}
	// editor-style note types plus the legacy values (note/event
	// still accepted so existing clients keep working).
	switch noteType {
	case "content", "seo", "warning", "notice", "event", "note", "source", "task", "review":
	default:
		return core.ElementNote{}, &ValidationError{Message: "Unsupported note type.", Fields: map[string][]string{"type": {noteType}}}
	}
	if strings.TrimSpace(note.Title) == "" && strings.TrimSpace(note.Description) == "" {
		return core.ElementNote{}, &ValidationError{Message: "Title or description missing.", Fields: map[string][]string{"title": {"required"}}}
	}
	note.Type = noteType
	created, err := s.store.InsertNote(ctx, kind, id, note, &userID)
	if err != nil {
		return core.ElementNote{}, fmt.Errorf("add note: %w", err)
	}
	return created, nil
}

// DeleteNote removes a note; the element rights of the note's element
// apply (resolved by the handler before the call).
func (s *ElementExtrasService) DeleteNote(ctx context.Context, access core.UserAccess, kind string, id int64, path string, noteID int64) error {
	if err := requireRight(access, elementCoreKind(kind), path, core.RightSave); err != nil {
		return err
	}
	return s.store.DeleteNote(ctx, kind, id, noteID)
}

// CleanupElement removes all extras of a deleted element (wired into
// the delete use cases of the three element services).
func (s *ElementExtrasService) CleanupElement(ctx context.Context, kind string, id int64) error {
	return s.store.CleanupElement(ctx, kind, id)
}

// --- helpers ---

// elementCoreKind maps the API kind onto the core element type.
func elementCoreKind(kind string) core.ElementType {
	switch kind {
	case core.ElementKindDocument:
		return core.ElementDocument
	case core.ElementKindAsset:
		return core.ElementAsset
	default:
		return core.ElementObject
	}
}

// stripSentinelPrefix shows a wrapped domain error without the
// sentinel prefix (shared by the extra validations).
func stripSentinelPrefix(err error) string {
	message := err.Error()
	for _, sentinel := range []string{core.ErrInvalid.Error(), core.ErrConflict.Error()} {
		message = strings.TrimPrefix(message, sentinel+": ")
	}
	return message
}
