package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// History returns the version list of a document, newest first.
func (s *DocumentService) History(ctx context.Context, access core.UserAccess, id int64) ([]versioning.Version, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if document == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
		return nil, err
	}
	return s.versions.List(ctx, core.ElementDocument, id)
}

// RestoreVersion loads an old page/snippet version into the working
// draft (§6.4 rule 5): the preview and the editor show it, publishing
// makes it live. A new save version documents the restore.
func (s *DocumentService) RestoreVersion(ctx context.Context, access core.UserAccess, userID int64, id int64, number int) (int, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return 0, err
	}
	if document == nil {
		return 0, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightSave); err != nil {
		return 0, err
	}
	if document.Type != core.DocumentTypeDocument && document.Type != core.DocumentTypeSnippet {
		return 0, fmt.Errorf("%w: only pages and snippets have versions with editables", core.ErrConflict)
	}
	version, err := s.versions.Get(ctx, core.ElementDocument, id, number)
	if err != nil {
		return 0, err
	}
	if version == nil {
		return 0, core.ErrNotFound
	}
	// A restore writes a new save version; hooks veto it like a save.
	// Snapshots predating the sanitizer are re-sanitized in decode.
	editables, err := s.decodeVersionEditables(ctx, access, id, version)
	if err != nil {
		return 0, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindDocument, hooks.ActionSave, id, document.Path, userID); err != nil {
		return 0, err
	}
	if err := s.documents.SaveEditablesDraft(store.WithDocumentWriter(ctx, userID), id, editables); err != nil {
		return 0, err
	}
	latest := s.latestVersion(ctx, id)
	result, err := s.insertVersion(ctx, versioning.Version{
		ElementType:   core.ElementDocument,
		ElementID:     id,
		Number:        latest + 1,
		Kind:          versioning.KindSave,
		UserID:        &userID,
		RestoredFrom:  &number,
		SchemaVersion: versioning.SchemaVersion,
		ContentHash:   version.ContentHash,
		Snapshot:      version.Snapshot,
	})
	if err != nil {
		return 0, err
	}
	// A restore discards the user's stale autosave draft (rule 3).
	if _, err := s.versions.DeleteDraftBefore(ctx, core.ElementDocument, id, userID, result.CreatedAt); err != nil {
		return 0, err
	}
	runHookAfter(s.hooks, ctx, core.ElementKindDocument, hooks.ActionSave, id, document.Path, userID)
	return result.Number, nil
}

// decodeVersionEditables reads the editables of one snapshot version
// (shared by preview and publish-version). Snapshot rows written
// before the sanitizer existed are re-sanitized at use, exactly like
// RestoreVersion.
func (s *DocumentService) decodeVersionEditables(ctx context.Context, access core.UserAccess, id int64, version *versioning.Version) ([]core.DocumentEditable, error) {
	var snapshot map[string]any
	if err := json.Unmarshal(version.Snapshot, &snapshot); err != nil {
		return nil, fmt.Errorf("decode snapshot: %w", err)
	}
	raw, ok := snapshot["editables"]
	if !ok {
		return nil, fmt.Errorf("%w: Version contains no editables", core.ErrInvalid)
	}
	editablesMap, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: Version contains no editables", core.ErrInvalid)
	}
	types, err := s.versionEditableTypes(ctx, id, snapshot["editable_types"])
	if err != nil {
		return nil, err
	}
	editables := make([]core.DocumentEditable, 0, len(editablesMap))
	for name, data := range editablesMap {
		encoded, err := json.Marshal(data)
		if err != nil {
			return nil, fmt.Errorf("encode editable %s: %w", name, err)
		}
		editables = append(editables, core.DocumentEditable{Name: name, Type: types[name], Data: encoded})
	}
	if err := s.validateBrickSettings(ctx, access, editables); err != nil {
		return nil, err
	}
	if err := s.validateAssetReferences(ctx, access, id, editables); err != nil {
		return nil, err
	}
	s.sanitizeEditables(editables)
	return editables, nil
}

// versionEditableTypes returns the editable types of a snapshot. Older
// snapshots have none: the type of the current row with the same name
// counts, and a name that exists nowhere stays without type (it is then
// sanitized like formatted text).
func (s *DocumentService) versionEditableTypes(ctx context.Context, id int64, stored any) (map[string]string, error) {
	types := map[string]string{}
	if recorded, ok := stored.(map[string]any); ok {
		for name, value := range recorded {
			if kind, ok := value.(string); ok {
				types[name] = kind
			}
		}
		return types, nil
	}
	for _, load := range []func(context.Context, int64) ([]core.DocumentEditable, error){s.documents.ListEditablesLive, s.documents.ListEditablesDraft} {
		rows, err := load(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.Type != "" {
				types[row.Name] = row.Type
			}
		}
	}
	return types, nil
}

// VersionEditables returns the sanitized editables of one version for
// the read-only version preview (can_view). Missing or malformed
// snapshots are errors, never an empty list — a broken preview must
// surface instead of silently showing the current state.
func (s *DocumentService) VersionEditables(ctx context.Context, access core.UserAccess, id int64, number int) (*versioning.Version, []core.DocumentEditable, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if document == nil {
		return nil, nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
		return nil, nil, err
	}
	if document.Type != core.DocumentTypeDocument && document.Type != core.DocumentTypeSnippet {
		return nil, nil, fmt.Errorf("%w: only pages and snippets have versions with preview", core.ErrConflict)
	}
	version, err := s.versions.Get(ctx, core.ElementDocument, id, number)
	if err != nil {
		return nil, nil, err
	}
	if version == nil {
		return nil, nil, core.ErrNotFound
	}
	editables, err := s.decodeVersionEditables(ctx, access, id, version)
	if err != nil {
		return nil, nil, err
	}
	return version, editables, nil
}

// PublishVersion publishes one old version directly (editor-style
// "Veröffentlichen" on a version card): the snapshot becomes live in
// one step. It reuses the regular publish path (rights, hooks,
// validation, sanitizing) after restoring the snapshot into the
// working draft, so a pre-publish hook veto aborts before anything
// goes live.
func (s *DocumentService) PublishVersion(ctx context.Context, access core.UserAccess, userID int64, id int64, number int) (int, error) {
	if _, err := s.RestoreVersion(ctx, access, userID, id, number); err != nil {
		return 0, err
	}
	editables, err := s.documents.ListEditablesDraft(ctx, id)
	if err != nil {
		return 0, err
	}
	return s.Publish(ctx, access, userID, id, editables)
}

func (s *DocumentService) latestVersion(ctx context.Context, id int64) int {
	history, err := s.versions.List(ctx, core.ElementDocument, id)
	if err != nil || len(history) == 0 {
		return 0
	}
	return history[0].Number
}

// versionAuthor returns user and actor kind of a version. The system (0)
// has no account.
func versionAuthor(userID int64) (user *int64, actorKind *string) {
	if userID == 0 {
		system := "system"
		return nil, &system
	}
	return &userID, nil
}

// insertVersion records a version. Two changes at the same moment get
// consecutive numbers.
func (s *DocumentService) insertVersion(ctx context.Context, version versioning.Version) (versioning.Version, error) {
	if version.UserID != nil {
		version.UserID, version.ActorKind = versionAuthor(*version.UserID)
	}
	for {
		stored, err := s.versions.Insert(ctx, version)
		if !errors.Is(err, core.ErrConflict) {
			return stored, err
		}
		latest := s.latestVersion(ctx, version.ElementID)
		if latest < version.Number {
			return versioning.Version{}, err
		}
		version.Number = latest + 1
	}
}
