package tonkago

// Search wiring extracted from app.go: OpenSearch service
// construction and per-element index updates. serve() only
// calls wireSearch.

import (
	"context"
	"errors"
	"fmt"
	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/eventbus"
	"github.com/tonkago/tonkago/internal/search"
	"github.com/tonkago/tonkago/internal/service"
	"log/slog"
	"strings"
	"time"
)

// wireSearch builds the search service (OpenSearch engine plus the
// element loaders) and subscribes it to the event bus so the index
// stays fresh without a full reindex.
func wireSearch(ctx context.Context, state *service.AppState, bus *eventbus.Bus) *search.Service {
	engine := search.NewOpenSearch(state.Config.SearchURL)
	if err := engine.Ping(ctx); err != nil {
		slog.Warn("opensearch not reachable, search disabled", "error", err)
		return nil
	}
	adminAccess := core.UserAccess{IsAdmin: true}

	// documentLoader walks the document tree.
	documentLoader := func(ctx context.Context) ([]search.Element, error) {
		elements := []search.Element{}
		var walk func(parentID int64) error
		walk = func(parentID int64) error {
			children, err := state.Documents.ListChildren(ctx, adminAccess, parentID)
			if err != nil {
				return err
			}
			for _, document := range children {
				elements = append(elements, search.Element{
					Kind: search.KindDocument, ID: document.ID, Path: document.Path,
					Title: document.SeoTitle, Language: document.Language,
					Published: document.Published, UpdatedAt: document.UpdatedAt,
				})
				// Links hold no children (backend refuses moves under
				// them); every other type can nest.
				if document.Type != "link" {
					if err := walk(document.ID); err != nil {
						return err
					}
				}
			}
			return nil
		}
		roots, err := state.Documents.ListRoots(ctx, adminAccess)
		if err != nil {
			return nil, err
		}
		for _, document := range roots {
			elements = append(elements, search.Element{
				Kind: search.KindDocument, ID: document.ID, Path: document.Path,
				Title: document.SeoTitle, Language: document.Language,
				Published: document.Published, UpdatedAt: document.UpdatedAt,
			})
			if document.Type != "link" {
				if err := walk(document.ID); err != nil {
					return nil, err
				}
			}
		}
		return elements, nil
	}

	// objectLoader walks the object tree.
	objectLoader := func(ctx context.Context) ([]search.Element, error) {
		elements := []search.Element{}
		var walk func(parentID int64) error
		walk = func(parentID int64) error {
			children, err := state.Objects.ListChildren(ctx, adminAccess, parentID)
			if err != nil {
				return err
			}
			for _, object := range children {
				elements = append(elements, search.Element{
					Kind: search.KindObject, ID: object.ID, Path: object.Path,
					Title: object.Key, Published: object.Published, UpdatedAt: object.UpdatedAt,
				})
				if object.Type == "folder" {
					if err := walk(object.ID); err != nil {
						return err
					}
				}
			}
			return nil
		}
		roots, err := state.Objects.ListRoots(ctx, adminAccess)
		if err != nil {
			return nil, err
		}
		for _, object := range roots {
			elements = append(elements, search.Element{
				Kind: search.KindObject, ID: object.ID, Path: object.Path,
				Title: object.Key, Published: object.Published, UpdatedAt: object.UpdatedAt,
			})
			if object.Type == "folder" {
				if err := walk(object.ID); err != nil {
					return nil, err
				}
			}
		}
		return elements, nil
	}

	// assetLoader walks the asset tree.
	assetLoader := func(ctx context.Context) ([]search.Element, error) {
		elements := []search.Element{}
		var walk func(parentID int64) error
		walk = func(parentID int64) error {
			children, err := state.Assets.ListChildren(ctx, adminAccess, parentID)
			if err != nil {
				return err
			}
			for _, asset := range children {
				elements = append(elements, search.Element{
					Kind: search.KindAsset, ID: asset.ID, Path: asset.Path,
					Title: asset.Filename, Published: true, UpdatedAt: parseAssetTime(asset.UpdatedAt),
				})
				if asset.Type == "folder" {
					if err := walk(asset.ID); err != nil {
						return err
					}
				}
			}
			return nil
		}
		roots, err := state.Assets.ListRoots(ctx, adminAccess)
		if err != nil {
			return nil, err
		}
		for _, asset := range roots {
			elements = append(elements, search.Element{
				Kind: search.KindAsset, ID: asset.ID, Path: asset.Path,
				Title: asset.Filename, Published: true, UpdatedAt: parseAssetTime(asset.UpdatedAt),
			})
			if asset.Type == "folder" {
				if err := walk(asset.ID); err != nil {
					return nil, err
				}
			}
		}
		return elements, nil
	}

	searchService := search.NewService(engine, documentLoader, objectLoader, assetLoader)

	// Index on bus events (durable, in order, retried): publishes,
	// object saves and moves update, deletes remove. Document saves are
	// drafts and stay out of the index until published.
	subscribeErr := bus.Subscribe(eventbus.Subscription{
		Name: "core.search", Pattern: "document.*,object.*,asset.*",
		Handle: func(ctx context.Context, event eventbus.Event) error {
			return searchEvent(ctx, searchService, state, event)
		},
	})
	if subscribeErr != nil {
		slog.Warn("search event subscription failed", "error", subscribeErr)
	}
	return searchService
}

// searchEvent applies one bus event to the index. An element that is
// gone by now is removed instead (a later delete event follows anyway).
func searchEvent(ctx context.Context, searchService *search.Service, state *service.AppState, event eventbus.Event) error {
	if event.ElementID < 1 || event.Kind == "" {
		return nil
	}
	_, action, _ := strings.Cut(event.Name, ".")
	switch action {
	case "delete":
		return searchService.RemoveElement(ctx, event.Kind, event.ElementID)
	case "save":
		if event.Kind == "document" {
			return nil
		}
	case "lock":
		return nil
	}
	if err := indexElement(ctx, searchService, state, event.Kind, event.ElementID); err != nil {
		if errors.Is(err, core.ErrNotFound) {
			return searchService.RemoveElement(ctx, event.Kind, event.ElementID)
		}
		return err
	}
	// A move or rename rewrites every descendant path: the index must
	// follow, or the rights filter of the search would judge descendants
	// by their old paths.
	if action == "move" || action == "rename" {
		subtreeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
		defer cancel()
		return indexDescendants(subtreeCtx, searchService, state, event.Kind, event.ElementID)
	}
	return nil
}

// maxIndexedDescendants bounds one subtree reindex; larger trees need
// a full reindex (studio settings).
const maxIndexedDescendants = 100_000

// indexDescendants reindexes every descendant of a moved or renamed
// element, breadth first.
func indexDescendants(ctx context.Context, searchService *search.Service, state *service.AppState, kind string, id int64) error {
	adminAccess := core.UserAccess{IsAdmin: true}
	queue := []int64{id}
	for indexed := 0; len(queue) > 0; {
		parent := queue[0]
		queue = queue[1:]
		var children []int64
		switch kind {
		case search.KindDocument:
			rows, err := state.Documents.ListChildren(ctx, adminAccess, parent)
			if err != nil {
				return err
			}
			for _, row := range rows {
				children = append(children, row.ID)
			}
		case search.KindObject:
			rows, err := state.Objects.ListChildren(ctx, adminAccess, parent)
			if err != nil {
				return err
			}
			for _, row := range rows {
				children = append(children, row.ID)
			}
		case search.KindAsset:
			rows, err := state.Assets.ListChildren(ctx, adminAccess, parent)
			if err != nil {
				return err
			}
			for _, row := range rows {
				children = append(children, row.ID)
			}
		default:
			return nil
		}
		for _, child := range children {
			if indexed++; indexed > maxIndexedDescendants {
				return fmt.Errorf("subtree of %s %d exceeds %d elements, run a full reindex", kind, id, maxIndexedDescendants)
			}
			if err := indexElement(ctx, searchService, state, kind, child); err != nil {
				return err
			}
			queue = append(queue, child)
		}
	}
	return nil
}

// indexElement loads one element (admin view) and stores its
// projection in the index.
func indexElement(ctx context.Context, searchService *search.Service, state *service.AppState, kind string, id int64) error {
	adminAccess := core.UserAccess{IsAdmin: true}
	switch kind {
	case search.KindDocument:
		document, err := state.Documents.Get(ctx, adminAccess, id)
		if err != nil {
			return err
		}
		if document == nil {
			return searchService.RemoveElement(ctx, kind, id)
		}
		return searchService.IndexElement(ctx, search.Element{
			Kind: search.KindDocument, ID: document.ID, Path: document.Path,
			Title: document.SeoTitle, Language: document.Language,
			Published: document.Published, UpdatedAt: document.UpdatedAt,
		})
	case search.KindObject:
		object, err := state.Objects.Get(ctx, adminAccess, id)
		if err != nil {
			return err
		}
		if object == nil {
			return searchService.RemoveElement(ctx, kind, id)
		}
		return searchService.IndexElement(ctx, search.Element{
			Kind: search.KindObject, ID: object.ID, Path: object.Path,
			Title: object.Key, Published: object.Published, UpdatedAt: object.UpdatedAt,
		})
	case search.KindAsset:
		asset, err := state.Assets.Get(ctx, adminAccess, id)
		if err != nil {
			return err
		}
		if asset == nil {
			return searchService.RemoveElement(ctx, kind, id)
		}
		return searchService.IndexElement(ctx, search.Element{
			Kind: search.KindAsset, ID: asset.ID, Path: asset.Path,
			Title: asset.Filename, Published: true, UpdatedAt: parseAssetTime(asset.UpdatedAt),
		})
	}
	return nil
}

// parseAssetTime parses the asset updated_at string (RFC3339; zero on
// failure).

// parseAssetTime parses the asset updated_at string (RFC3339; zero on
// failure).
func parseAssetTime(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

// restoreDocument recreates a document from a recycle bin payload at
// its original parent (root when the parent is gone).
