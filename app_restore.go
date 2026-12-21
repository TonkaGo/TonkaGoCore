package tonkago

// Recycle-bin restore payloads extracted from app.go
// (document/asset/object restore-by-payload helpers).

import (
	"context"
	"encoding/json"
	"fmt"
	"path"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
)

// restoreDocument recreates a document from a recycle bin payload at
// its original path and site.
func restoreDocument(ctx context.Context, state *service.AppState, payload string, userID int64) (string, error) {
	var snapshot struct {
		core.Document
		BoundaryID *int64
	}
	if err := json.Unmarshal([]byte(payload), &snapshot); err != nil {
		return "", fmt.Errorf("document payload: %w", err)
	}
	document := snapshot.Document
	if err := state.Documents.CheckRestoreSite(ctx, document, snapshot.BoundaryID); err != nil {
		return "", err
	}
	adminAccess := core.UserAccess{IsAdmin: true, UserID: userID}
	var parentID *int64
	if document.ParentID != nil {
		// A restored parent has a new ID. Resolve the recorded location again.
		parent, err := state.Documents.GetByPath(ctx, adminAccess, path.Dir(document.Path))
		if err != nil {
			return "", err
		}
		if parent == nil || parent.SiteID != document.SiteID {
			return "", fmt.Errorf("%w: ursprünglicher übergeordneter Pfad fehlt", core.ErrConflict)
		}
		parentID = &parent.ID
	}
	created, err := state.Documents.Create(ctx, adminAccess, userID, core.NewDocument{
		SiteID:    document.SiteID,
		ParentID:  parentID,
		Key:       document.Key,
		Type:      document.Type,
		Template:  document.Template,
		Language:  document.Language,
		SortIndex: document.SortIndex,
	})
	if err != nil {
		return "", fmt.Errorf("restore document: %w", err)
	}
	// SEO/Nav settings are not part of NewDocument: restore them via
	// UpdateSettings.
	if document.SeoTitle != "" {
		document.ID = created.ID
		document.Path = created.Path
		if _, err := state.Documents.UpdateSettings(ctx, adminAccess, created.ID, document); err != nil {
			return created.Path, nil // content restored; settings best-effort
		}
	}
	return created.Path, nil
}

// restoreAsset recreates an asset (folder or file) from a bin payload;
// file content stays content-addressed in the storage (no GC yet), so
// the row simply points at the same key.
func restoreAsset(ctx context.Context, state *service.AppState, payload string, userID int64) (string, error) {
	var asset core.Asset
	if err := json.Unmarshal([]byte(payload), &asset); err != nil {
		return "", fmt.Errorf("asset payload: %w", err)
	}
	adminAccess := core.UserAccess{IsAdmin: true, UserID: userID}
	var parentID *int64
	if asset.ParentID != nil {
		// A restored parent has a new ID. Resolve the recorded location again.
		parent, err := state.Assets.GetByPath(ctx, adminAccess, path.Dir(asset.Path))
		if err != nil {
			return "", err
		}
		if parent == nil {
			return "", fmt.Errorf("%w: ursprünglicher übergeordneter Pfad fehlt", core.ErrConflict)
		}
		parentID = &parent.ID
	}
	if asset.Type == core.AssetTypeFolder {
		created, err := state.Assets.CreateFolder(ctx, adminAccess, userID, parentID, asset.Filename)
		if err != nil {
			return "", fmt.Errorf("restore asset folder: %w", err)
		}
		return created.Path, nil
	}
	created, err := state.Assets.RestoreFile(ctx, adminAccess, parentID, asset)
	if err != nil {
		return "", fmt.Errorf("restore asset file: %w", err)
	}
	return created.Path, nil
}

// restoreObject recreates an object (folder or class instance) from a
// bin payload.
func restoreObject(ctx context.Context, state *service.AppState, payload string, userID int64) (string, error) {
	var object core.Object
	if err := json.Unmarshal([]byte(payload), &object); err != nil {
		return "", fmt.Errorf("object payload: %w", err)
	}
	adminAccess := core.UserAccess{IsAdmin: true, UserID: userID}
	var parentID *int64
	if object.ParentID != nil {
		// A restored parent has a new ID. Resolve the recorded location again.
		parent, err := state.Objects.GetByPath(ctx, adminAccess, path.Dir(object.Path))
		if err != nil {
			return "", err
		}
		if parent == nil {
			return "", fmt.Errorf("%w: ursprünglicher übergeordneter Pfad fehlt", core.ErrConflict)
		}
		parentID = &parent.ID
	}
	if object.Type == "folder" {
		created, err := state.Objects.CreateFolder(ctx, adminAccess, userID, parentID, object.Key, object.SortIndex)
		if err != nil {
			return "", fmt.Errorf("restore object folder: %w", err)
		}
		return created.Path, nil
	}
	// Class instances: the payload carries the ClassID, the class name
	// resolves at restore time (the class definition may have changed).
	className := ""
	if object.ClassID != nil {
		class, err := state.Classes.Get(ctx, *object.ClassID)
		if err == nil && class != nil {
			className = class.Name
		}
	}
	if className == "" {
		return "", fmt.Errorf("%w: Klasse des Objekts nicht gefunden", core.ErrConflict)
	}
	var data map[string]any
	if len(object.Data) > 0 {
		if err := json.Unmarshal(object.Data, &data); err != nil {
			return "", fmt.Errorf("object data: %w", err)
		}
	}
	created, err := state.Objects.CreateObject(ctx, adminAccess, userID, parentID, object.Key, className, data, object.SortIndex)
	if err != nil {
		return "", fmt.Errorf("restore object: %w", err)
	}
	return created.Path, nil
}

// The element-schedule dispatcher runs as the core:schedule-dispatch
// cron job registered in serve (see jobs.Scheduler).

// usernameLookup resolves lock holder names for the studio (admin
// read; failures leave the name empty).
