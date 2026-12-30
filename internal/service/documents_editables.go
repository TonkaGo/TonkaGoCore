package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/htmlsan"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/events"
	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// Publish writes the given editables to the live state and records a
// publish version (rule 6, §6.4).
// SaveEditables stores the working draft (rule 3) and records a save
// version. The live state of a published document stays untouched; the
// preview shows the draft for editors.
func (s *DocumentService) SaveEditables(ctx context.Context, access core.UserAccess, userID int64, id int64, editables []core.DocumentEditable) (int, error) {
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
	if document.Type != core.DocumentTypeDocument && document.Type != core.DocumentTypeSnippet && document.Type != core.DocumentTypeEmail {
		return 0, fmt.Errorf("%w: only pages, snippets and emails have editables", core.ErrConflict)
	}
	if err := s.validateBrickSettings(ctx, access, editables); err != nil {
		return 0, err
	}
	if err := s.validateAssetReferences(ctx, access, id, editables); err != nil {
		return 0, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindDocument, hooks.ActionSave, id, document.Path, userID); err != nil {
		return 0, err
	}

	// Normalize before storing (doubly-encoded strings → objects) and
	// build the version snapshot from the clean shape.
	if document.Type == core.DocumentTypeEmail {
		for i := range editables {
			editables[i].Data = normalizeEditableData(editables[i].Data)
		}
	}
	s.sanitizeEditables(editables)
	if err := s.normalizeReferences(ctx, id, editables); err != nil {
		return 0, err
	}
	editablesMap := map[string]any{}
	for i := range editables {
		editables[i].Data = normalizeEditableData(editables[i].Data)
		var decoded any
		if err := json.Unmarshal(editables[i].Data, &decoded); err != nil {
			return 0, fmt.Errorf("decode editable %s: %w", editables[i].Name, err)
		}
		editablesMap[editables[i].Name] = decoded
	}

	// Previous editables for the change list of the event log (draft,
	// else live; best effort).
	var previous []core.DocumentEditable
	if s.hooks != nil {
		previous, _ = s.documents.ListEditablesDraft(ctx, id)
		if len(previous) == 0 {
			previous, _ = s.documents.ListEditablesLive(ctx, id)
		}
	}
	if err := s.documents.SaveEditablesDraft(store.WithDocumentWriter(ctx, userID), id, editables); err != nil {
		return 0, err
	}

	snapshot := map[string]any{"editables": editablesMap, "editable_types": editableTypes(editables)}
	hash, err := versioning.ContentHash(snapshot)
	if err != nil {
		return 0, err
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return 0, err
	}
	latest := s.latestVersion(ctx, id)
	result, err := s.versions.Insert(ctx, versioning.Version{
		ElementType:   core.ElementDocument,
		ElementID:     id,
		Number:        latest + 1,
		Kind:          versioning.KindSave,
		UserID:        &userID,
		SchemaVersion: versioning.SchemaVersion,
		ContentHash:   hash,
		Snapshot:      data,
	})
	if err != nil {
		return 0, err
	}
	// An explicit save discards autosave drafts that are not newer than
	// this version; a concurrent newer autosave draft survives (rule 3).
	if _, err := s.versions.DeleteDraftBefore(ctx, core.ElementDocument, id, userID, result.CreatedAt); err != nil {
		return 0, err
	}
	runHookAfterData(s.hooks, ctx, core.ElementKindDocument, hooks.ActionSave, id, document.Path, userID,
		changedData(editableValues(previous), editableValues(editables)))
	return result.Number, nil
}

// SaveAutoSaveDraft upserts the calling user's autosave draft (rule 3,
// §5.7): validated and sanitized like an explicit save, but without a
// version, without changing the shared working draft and without save
// hooks. The snapshot carries typed editable rows so the editor and the
// preview can resume the draft directly.
func (s *DocumentService) SaveAutoSaveDraft(ctx context.Context, access core.UserAccess, userID int64, id int64, editables []core.DocumentEditable) (*versioning.Draft, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if document == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightSave); err != nil {
		return nil, err
	}
	if document.Type != core.DocumentTypeDocument && document.Type != core.DocumentTypeSnippet && document.Type != core.DocumentTypeEmail {
		return nil, fmt.Errorf("%w: only pages, snippets and emails have editables", core.ErrConflict)
	}
	if err := s.validateBrickSettings(ctx, access, editables); err != nil {
		return nil, err
	}
	if err := s.validateAssetReferences(ctx, access, id, editables); err != nil {
		return nil, err
	}
	if document.Type == core.DocumentTypeEmail {
		for i := range editables {
			editables[i].Data = normalizeEditableData(editables[i].Data)
		}
	}
	s.sanitizeEditables(editables)
	if err := s.normalizeReferences(ctx, id, editables); err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(editables))
	for i := range editables {
		editables[i].Data = normalizeEditableData(editables[i].Data)
		var decoded any
		if err := json.Unmarshal(editables[i].Data, &decoded); err != nil {
			return nil, fmt.Errorf("decode editable %s: %w", editables[i].Name, err)
		}
		rows = append(rows, map[string]any{"name": editables[i].Name, "type": editables[i].Type, "data": decoded})
	}
	data, err := json.Marshal(map[string]any{"editables": rows})
	if err != nil {
		return nil, err
	}
	base := s.latestVersion(ctx, id)
	if err := s.versions.UpsertDraft(ctx, versioning.Draft{
		ElementType: core.ElementDocument,
		ElementID:   id,
		UserID:      userID,
		BaseVersion: &base,
		Snapshot:    data,
	}); err != nil {
		return nil, err
	}
	return s.versions.GetDraft(ctx, core.ElementDocument, id, userID)
}

// AutoSaveDraft returns the calling user's autosave draft, or nil when
// none exists.
func (s *DocumentService) AutoSaveDraft(ctx context.Context, access core.UserAccess, userID int64, id int64) (*versioning.Draft, error) {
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
	return s.versions.GetDraft(ctx, core.ElementDocument, id, userID)
}

// AutoSaveDraftEditables decodes the autosave draft snapshot into typed
// editable rows for the GET endpoint and the preview overlay.
func (s *DocumentService) AutoSaveDraftEditables(ctx context.Context, access core.UserAccess, userID int64, id int64) (*versioning.Draft, []core.DocumentEditable, error) {
	draft, err := s.AutoSaveDraft(ctx, access, userID, id)
	if err != nil || draft == nil {
		return nil, nil, err
	}
	var body struct {
		Editables []core.DocumentEditable `json:"editables"`
	}
	if err := json.Unmarshal(draft.Snapshot, &body); err != nil {
		return nil, nil, fmt.Errorf("decode autosave draft: %w", err)
	}
	return draft, body.Editables, nil
}

// DraftEditables returns what the calling user sees in the editor: the
// working state with the own autosave draft on top.
func (s *DocumentService) DraftEditables(ctx context.Context, access core.UserAccess, userID int64, id int64) ([]core.DocumentEditable, error) {
	editables, err := s.WorkingEditables(ctx, access, id)
	if err != nil {
		return nil, err
	}
	_, draft, err := s.AutoSaveDraftEditables(ctx, access, userID, id)
	if err != nil {
		return nil, err
	}
	merged := slices.Clone(editables)
	for _, row := range draft {
		if index := slices.IndexFunc(merged, func(editable core.DocumentEditable) bool { return editable.Name == row.Name }); index >= 0 {
			merged[index].Data = row.Data
		} else {
			merged = append(merged, row)
		}
	}
	return merged, nil
}

// DiscardAutoSaveDraft removes the calling user's autosave draft
// ("Entwurf verwerfen") and reports whether one existed.
func (s *DocumentService) DiscardAutoSaveDraft(ctx context.Context, access core.UserAccess, userID int64, id int64) (bool, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return false, err
	}
	if document == nil {
		return false, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightSave); err != nil {
		return false, err
	}
	return s.versions.DeleteDraft(ctx, core.ElementDocument, id, userID)
}

// Publish writes the given editables to the live state and records a
// publish version (rule 6, §6.4).
func (s *DocumentService) Publish(ctx context.Context, access core.UserAccess, userID int64, id int64, editables []core.DocumentEditable) (int, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return 0, err
	}
	if document == nil {
		return 0, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightPublish); err != nil {
		return 0, err
	}
	// Save and publish are separate rights: without save, only the
	// stored state (draft or live) may go live, not new content.
	if !access.Allows(core.ElementDocument, document.Path, core.RightSave) {
		if err := s.requireStoredEditables(ctx, id, editables); err != nil {
			return 0, err
		}
	}
	if err := s.validateBrickSettings(ctx, access, editables); err != nil {
		return 0, err
	}
	if err := s.validateAssetReferences(ctx, access, id, editables); err != nil {
		return 0, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindDocument, hooks.ActionPublish, id, document.Path, userID); err != nil {
		return 0, err
	}

	// Link, folder and email documents have no page snapshot; publish
	// writes the given editables (email body) and the settings state.
	if document.Type != core.DocumentTypeDocument && document.Type != core.DocumentTypeSnippet {
		if document.Type != core.DocumentTypeLink && document.Type != core.DocumentTypeFolder && document.Type != core.DocumentTypeEmail {
			return 0, fmt.Errorf("%w: Type cannot be published", core.ErrConflict)
		}
		if document.Type == core.DocumentTypeLink {
			if err := validateLinkDocument(*document); err != nil {
				return 0, err
			}
			if err := s.authorizeLinkTarget(ctx, access, id, *document); err != nil {
				return 0, err
			}
		}
		var emailContent map[string]any
		if document.Type == core.DocumentTypeEmail {
			for i := range editables {
				editables[i].Data = normalizeEditableData(editables[i].Data)
			}
			s.sanitizeEditables(editables)
			if err := s.normalizeReferences(ctx, id, editables); err != nil {
				return 0, err
			}
			emailContent = make(map[string]any, len(editables))
			for _, editable := range editables {
				var value any
				if err := json.Unmarshal(normalizeEditableData(editable.Data), &value); err != nil {
					return 0, fmt.Errorf("decode email editable %s: %w", editable.Name, err)
				}
				emailContent[editable.Name] = value
			}
		}
		if document.Type != core.DocumentTypeEmail {
			// Link and folder documents also store the given editables;
			// sanitize wysiwyg content here too so a later render cannot
			// emit raw attacker HTML (the email branch already did).
			s.sanitizeEditables(editables)
		}
		if err := s.documents.ReplaceEditablesLive(store.WithDocumentWriter(ctx, userID), id, editables); err != nil {
			return 0, err
		}
		if _, err := s.documents.SetPublished(ctx, id, true); err != nil {
			return 0, err
		}
		latest := s.latestVersion(ctx, id)
		snapshot := map[string]any{
			"link_target": document.LinkTarget,
			"nav_name":    document.NavName,
		}
		if document.LinkDocumentID != nil {
			snapshot["link_document_id"] = *document.LinkDocumentID
		}
		if document.LinkAssetID != nil {
			snapshot["link_asset_id"] = *document.LinkAssetID
		}
		if document.Type == core.DocumentTypeEmail {
			snapshot["email_subject"] = document.EmailSubject
			snapshot["email_from"] = document.EmailFrom
			snapshot["email_to"] = document.EmailTo
			snapshot["email_reply_to"] = document.EmailReplyTo
			snapshot["email_cc"] = document.EmailCc
			snapshot["email_bcc"] = document.EmailBcc
			snapshot["template"] = document.Template
			snapshot["editables"] = emailContent
			snapshot["editable_types"] = editableTypes(editables)
		}
		hash, err := versioning.ContentHash(snapshot)
		if err != nil {
			return 0, err
		}
		data, err := json.Marshal(snapshot)
		if err != nil {
			return 0, err
		}
		result, err := s.versions.Insert(ctx, versioning.Version{
			ElementType:   core.ElementDocument,
			ElementID:     id,
			Number:        latest + 1,
			Kind:          versioning.KindPublish,
			UserID:        &userID,
			SchemaVersion: versioning.SchemaVersion,
			ContentHash:   hash,
			Snapshot:      data,
		})
		if err != nil {
			return 0, err
		}
		// Publishing discards the user's stale autosave draft (rule 3).
		if _, err := s.versions.DeleteDraftBefore(ctx, core.ElementDocument, id, userID, result.CreatedAt); err != nil {
			return 0, err
		}
		if document.Type == core.DocumentTypeEmail {
			if err := s.documents.ClearEditablesDraft(ctx, id); err != nil {
				return 0, err
			}
		}
		runHookAfter(s.hooks, ctx, core.ElementKindDocument, hooks.ActionPublish, id, document.Path, userID)
		return result.Number, nil
	}

	// Sanitize first: the live state, the draft and the version
	// snapshot must all carry clean HTML.
	s.sanitizeEditables(editables)
	if err := s.normalizeReferences(ctx, id, editables); err != nil {
		return 0, err
	}
	if err := s.documents.ReplaceEditablesLive(store.WithDocumentWriter(ctx, userID), id, editables); err != nil {
		return 0, err
	}
	if _, err := s.documents.SetPublished(ctx, id, true); err != nil {
		return 0, err
	}

	// Version snapshot: document fields + editables in one canonical map.
	editablesMap := map[string]any{}
	for i := range editables {
		editables[i].Data = normalizeEditableData(editables[i].Data)
		var decoded any
		if err := json.Unmarshal(editables[i].Data, &decoded); err != nil {
			return 0, fmt.Errorf("decode editable %s: %w", editables[i].Name, err)
		}
		editablesMap[editables[i].Name] = decoded
	}
	snapshot := map[string]any{"editables": editablesMap, "editable_types": editableTypes(editables)}
	hash, err := versioning.ContentHash(snapshot)
	if err != nil {
		return 0, err
	}
	latest := s.latestVersion(ctx, id)

	data, err := json.Marshal(snapshot)
	if err != nil {
		return 0, err
	}
	result, err := s.versions.Insert(ctx, versioning.Version{
		ElementType:   core.ElementDocument,
		ElementID:     id,
		Number:        latest + 1,
		Kind:          versioning.KindPublish,
		UserID:        &userID,
		SchemaVersion: versioning.SchemaVersion,
		ContentHash:   hash,
		Snapshot:      data,
	})
	if err != nil {
		return 0, err
	}
	// Publishing discards the user's stale autosave draft (rule 3).
	if _, err := s.versions.DeleteDraftBefore(ctx, core.ElementDocument, id, userID, result.CreatedAt); err != nil {
		return 0, err
	}
	// Publish discards the working draft (rule 5).
	if err := s.documents.ClearEditablesDraft(ctx, id); err != nil {
		return 0, err
	}
	if document.StaticEnabled {
		_ = s.documents.ClearStaticGenerated(ctx, id)
	}
	s.emitEvent(events.Event{Type: events.TypeDocumentPublished, Kind: events.KindDocument, ID: id})
	runHookAfter(s.hooks, ctx, core.ElementKindDocument, hooks.ActionPublish, id, document.Path, userID)
	return result.Number, nil
}

// Unpublish takes a published document offline: published=false plus an
// unpublish version (the live editables stay, a re-publish keeps them).
// Idempotent: an already unpublished document returns the latest number
// without writing.
func (s *DocumentService) Unpublish(ctx context.Context, access core.UserAccess, userID int64, id int64) (int, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return 0, err
	}
	if document == nil {
		return 0, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightPublish); err != nil {
		return 0, err
	}
	if !document.Published {
		return s.latestVersion(ctx, id), nil
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindDocument, hooks.ActionUnpublish, id, document.Path, userID); err != nil {
		return 0, err
	}
	if _, err := s.documents.SetPublished(ctx, id, false); err != nil {
		return 0, err
	}
	// Snapshot the offline state (live editables for pages/snippets,
	// link/nav fields for the other types).
	snapshot := map[string]any{"published": false}
	if document.Type == core.DocumentTypeDocument || document.Type == core.DocumentTypeSnippet {
		editablesMap := map[string]any{}
		editables, err := s.documents.ListEditablesLive(ctx, id)
		if err != nil {
			return 0, err
		}
		for _, editable := range editables {
			var decoded any
			if err := json.Unmarshal(editable.Data, &decoded); err != nil {
				return 0, fmt.Errorf("decode editable %s: %w", editable.Name, err)
			}
			editablesMap[editable.Name] = decoded
		}
		snapshot["editables"] = editablesMap
	} else {
		snapshot["nav_name"] = document.NavName
		if document.Type == core.DocumentTypeLink {
			snapshot["link_target"] = document.LinkTarget
		}
	}
	hash, err := versioning.ContentHash(snapshot)
	if err != nil {
		return 0, err
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return 0, err
	}
	latest := s.latestVersion(ctx, id)
	result, err := s.versions.Insert(ctx, versioning.Version{
		ElementType:   core.ElementDocument,
		ElementID:     id,
		Number:        latest + 1,
		Kind:          versioning.KindUnpublish,
		UserID:        &userID,
		SchemaVersion: versioning.SchemaVersion,
		ContentHash:   hash,
		Snapshot:      data,
	})
	if err != nil {
		return 0, err
	}
	if document.StaticEnabled {
		_ = s.documents.ClearStaticGenerated(ctx, id)
	}
	s.emitEvent(events.Event{Type: events.TypeDocumentUnpublished, Kind: events.KindDocument, ID: id})
	runHookAfter(s.hooks, ctx, core.ElementKindDocument, hooks.ActionUnpublish, id, document.Path, userID)
	return result.Number, nil
}

// EmailBody returns the body editables of an email document: the live
// set for published documents, the working draft otherwise (the sender
// reads the current state, editor-style).
func (s *DocumentService) EmailBody(ctx context.Context, document *core.Document) ([]core.DocumentEditable, error) {
	var editables []core.DocumentEditable
	var err error
	if document.Published {
		editables, err = s.documents.ListEditablesLive(ctx, document.ID)
	} else {
		editables, err = s.documents.ListEditablesDraft(ctx, document.ID)
	}
	if err != nil {
		return nil, err
	}
	site, err := s.sourceSite(ctx, document.ID)
	if err != nil {
		return nil, err
	}
	return core.ResolveLinkValues(editables, s.MailReferenceResolver(ctx, site))
}

// editableTypes maps the editable names to their types for the version
// snapshot, so a restored version keeps them.
func editableTypes(editables []core.DocumentEditable) map[string]any {
	types := make(map[string]any, len(editables))
	for _, editable := range editables {
		types[editable.Name] = editable.Type
	}
	return types
}

// normalizeEditableData unwraps a doubly-encoded JSON string: clients
// sometimes send data as {"data": "{\"bricks\":...}"} (string instead of
// object); both shapes store identically afterwards.
func normalizeEditableData(data json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 1 && trimmed[0] == '"' {
		var inner string
		if err := json.Unmarshal(trimmed, &inner); err == nil && json.Valid([]byte(inner)) {
			return json.RawMessage(inner)
		}
	}
	return data
}

// sanitizeEditables sanitizes wysiwyg content in place before storage:
// flat wysiwyg editables and wysiwyg brick fields inside area rows go
// through the shared HTML allowlist (script, handler and unsafe URL
// content never reach the store).
func (s *DocumentService) sanitizeEditables(editables []core.DocumentEditable) {
	for i := range editables {
		// Doubly-encoded data would pass the sanitizer as a plain string
		// and be unwrapped later.
		editables[i].Data = normalizeEditableData(editables[i].Data)
		// Templates match rows without a type with any editable, so
		// they get the same treatment as formatted text. The type is
		// client input and the renderer treats it case-insensitively
		// (typeOf maps "Wysiwyg" to "wysiwyg"), so match it the same way
		// here: a row stored as "Wysiwyg" must not skip the sanitizer
		// and then render raw.
		if strings.EqualFold(strings.TrimSpace(editables[i].Type), "wysiwyg") || (editables[i].Type == "" && bytes.ContainsAny(editables[i].Data, "<\\")) {
			editables[i].Data = sanitizeWysiwygText(editables[i].Data)
		}
		// Area rows are recognized by name: the type is client input.
		if !strings.HasPrefix(editables[i].Name, "areas:") || s.bricks == nil {
			continue
		}
		var parsed struct {
			Bricks []struct {
				ID   string         `json:"id"`
				Type string         `json:"type"`
				Data map[string]any `json:"data"`
			} `json:"bricks"`
		}
		decoder := json.NewDecoder(bytes.NewReader(editables[i].Data))
		decoder.UseNumber()
		if err := decoder.Decode(&parsed); err != nil {
			continue
		}
		changed := false
		for j := range parsed.Bricks {
			brickType, ok := s.bricks.Type(parsed.Bricks[j].Type)
			if !ok {
				continue
			}
			for _, field := range brickType.Fields {
				if field.Type != "wysiwyg" {
					continue
				}
				raw, present := parsed.Bricks[j].Data[field.Name]
				if !present {
					continue
				}
				var text string
				if value, ok := raw.(string); ok {
					text = value
				} else if number, ok := raw.(json.Number); ok {
					text = string(number)
				} else {
					continue
				}
				if clean := htmlsan.Sanitize(text); clean != text {
					parsed.Bricks[j].Data[field.Name] = clean
					changed = true
				}
			}
		}
		if changed {
			if data, err := json.Marshal(parsed); err == nil {
				editables[i].Data = data
			}
		}
	}
}

// --- System identity (bundle automations, ARCHITECTURE §Erweiterbarkeit)
// Mirrors the object system paths: bundles acting with Access.UserID 0
// (system) create, save, publish and delete documents through the same
// validation, hooks and recycle-bin machinery as the studio, without a
// user account.

// CreateSystemDocument creates a document with the system identity.
func (s *DocumentService) CreateSystemDocument(ctx context.Context, document core.NewDocument) (core.Document, error) {
	return s.Create(ctx, core.UserAccess{IsAdmin: true}, 0, document)
}

// SaveSystemEditables saves the working draft of a document as the
// system (validated + sanitized like a studio save).
func (s *DocumentService) SaveSystemEditables(ctx context.Context, id int64, editables []core.DocumentEditable) (int, error) {
	return s.SaveEditables(ctx, core.UserAccess{IsAdmin: true}, 0, id, editables)
}

// PublishSystemDocument publishes a document as the system.
func (s *DocumentService) PublishSystemDocument(ctx context.Context, id int64, editables []core.DocumentEditable) (int, error) {
	return s.Publish(ctx, core.UserAccess{IsAdmin: true}, 0, id, editables)
}

// UnpublishSystemDocument unpublishes a document as the system.
func (s *DocumentService) UnpublishSystemDocument(ctx context.Context, id int64) (int, error) {
	return s.Unpublish(ctx, core.UserAccess{IsAdmin: true}, 0, id)
}

// DeleteSystemDocument deletes a document subtree as the system
// (recycle-bin snapshot included).
func (s *DocumentService) DeleteSystemDocument(ctx context.Context, id int64) error {
	return s.Delete(ctx, core.UserAccess{IsAdmin: true}, id)
}

// UpdateSystemDocumentSettings replaces SEO/navigation fields as the system.
func (s *DocumentService) UpdateSystemDocumentSettings(ctx context.Context, id int64, settings core.Document) (core.Document, error) {
	return s.UpdateSettings(ctx, core.UserAccess{IsAdmin: true}, id, settings)
}

// sanitizeWysiwygText sanitizes the {"text": "<html>"} payload of one
// flat wysiwyg editable.
func sanitizeWysiwygText(data json.RawMessage) json.RawMessage {
	var payload struct {
		Text string `json:"text"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil || payload.Text == "" {
		return data
	}
	clean := htmlsan.Sanitize(payload.Text)
	if clean == payload.Text {
		return data
	}
	encoded, err := json.Marshal(map[string]string{"text": clean})
	if err != nil {
		return data
	}
	return encoded
}
