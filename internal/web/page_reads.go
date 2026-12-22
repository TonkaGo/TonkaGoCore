package web

import (
	"context"
	"fmt"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
)

// A page and its nested snippets share the same published lookups.
// Rendered HTML, form values and controller results are never memoized here.
type pageReads struct {
	render.ObjectLister
	object    func(context.Context, objectKey) (*core.ObjectSummary, error)
	asset     func(context.Context, int64) (*core.Asset, error)
	document  func(context.Context, int64) (*core.Document, error)
	byPath    func(context.Context, string) (*core.Document, error)
	children  func(context.Context, int64) ([]core.Document, error)
	editables func(context.Context, int64) ([]core.DocumentEditable, error)
	thumbnail func(context.Context, string) (*core.ThumbnailConfig, error)
}

type objectKey struct {
	id   int64
	path string
	byID bool
}

func (r *pageReads) ObjectForTemplate(ctx context.Context, id *int64, path string) (*core.ObjectSummary, error) {
	key := objectKey{path: path}
	if id != nil {
		key.id = *id
		key.byID = true
	}
	return r.object(ctx, key)
}

func (s *SiteRenderer) newPageReads() *pageReads {
	admin := core.UserAccess{IsAdmin: true}
	return &pageReads{
		ObjectLister: s.State.Objects,
		object: render.PageLookup(func(ctx context.Context, k objectKey) (*core.ObjectSummary, error) {
			var id *int64
			if k.byID {
				id = &k.id
			}
			return s.State.Objects.ObjectForTemplate(ctx, id, k.path)
		}),
		asset: render.PageLookup(func(ctx context.Context, id int64) (*core.Asset, error) {
			if s.State.Assets == nil {
				return nil, fmt.Errorf("asset service unavailable")
			}
			return s.State.Assets.Get(ctx, admin, id)
		}),
		document: render.PageLookup(func(ctx context.Context, id int64) (*core.Document, error) {
			doc, err := s.State.Documents.Get(ctx, admin, id)
			if err != nil || doc == nil || !doc.Published {
				return nil, err
			}
			return doc, nil
		}),
		byPath: render.PageLookup(s.State.Documents.GetPublishedByPath),
		children: render.PageLookup(func(ctx context.Context, id int64) ([]core.Document, error) {
			children, err := s.State.Documents.ListChildren(ctx, admin, id)
			if err != nil {
				return nil, err
			}
			published := make([]core.Document, 0, len(children))
			for _, child := range children {
				if child.Published {
					published = append(published, child)
				}
			}
			return published, nil
		}),
		editables: render.PageLookup(s.State.Documents.ListEditablesPublished),
		thumbnail: render.PageLookup(s.State.Thumbnails.GetByName),
	}
}

func (r *pageReads) bind(view *render.DocumentView) {
	view.SetAssetLookup(r.asset)
	view.SetDocumentLookup(r.document)
	view.SetDocumentByPath(r.byPath)
	view.SetDocumentChildren(r.children)
}
