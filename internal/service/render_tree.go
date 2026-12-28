package service

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/site"
)

type treeSource[T any] interface {
	Get(context.Context, core.UserAccess, int64) (*T, error)
	GetByPath(context.Context, core.UserAccess, string) (*T, error)
	ListChildren(context.Context, core.UserAccess, int64) ([]T, error)
}

type treeScope struct {
	ctx     context.Context
	user    core.UserAccess
	preview bool
	// published leaves out unpublished entries of a preview, except the
	// document that is shown.
	published bool
	self      int64
	view      *render.DocumentView
}

func bindTree[T any](s treeScope, kind core.ElementType, source treeSource[T], convert func(*T) (site.TreeNode, int, bool)) site.Tree {
	visible := func(row *T) (site.TreeNode, int, bool) {
		n, count, ok := convert(row)
		return n, count, ok && s.user.Allows(kind, n.Path, core.RightView)
	}
	type key struct {
		id   int64
		path string
	}
	lookup := func(ctx context.Context, k key) (*site.TreeNode, error) {
		var row *T
		var err error
		if k.id > 0 {
			row, err = source.Get(ctx, s.user, k.id)
		} else {
			row, err = source.GetByPath(ctx, s.user, k.path)
		}
		if err != nil || row == nil {
			return nil, err
		}
		n, _, ok := visible(row)
		if !ok {
			return nil, nil
		}
		return &n, nil
	}
	children := func(ctx context.Context, id int64) ([]site.TreeNode, error) {
		rows, err := source.ListChildren(ctx, s.user, id)
		if err != nil {
			return nil, err
		}
		out := make([]site.TreeNode, 0, len(rows))
		for i := range rows {
			n, count, ok := visible(&rows[i])
			if !ok {
				continue
			}
			if count == 0 {
				n = n.AsLeaf()
			}
			out = append(out, n)
		}
		return out, nil
	}
	if !s.preview {
		lookup = render.PageLookup(lookup)
		children = render.PageLookup(children)
	}
	return site.NewTree(func(id int64, path string) *site.TreeNode {
		n, err := lookup(s.ctx, key{id, path})
		if err != nil || n == nil {
			return nil
		}
		// Controller code may modify a returned node. Keep the cached value private.
		copyNode := *n
		return &copyNode
	}, func(id int64) []site.TreeNode {
		rows, _ := children(s.ctx, id)
		return rows
	}, func(key string) int64 {
		v, err := s.view.Property(key)
		if err != nil || v == nil || v.Type != string(kind) || v.Path == "" {
			return 0
		}
		return v.ID
	})
}

func treeParent(id *int64) int64 {
	if id != nil {
		return *id
	}
	return 0
}

// BindTrees installs lazy lookups. A nil caller selects published content.
func BindTrees(ctx context.Context, state *AppState, view *render.DocumentView, siteID int64, caller *core.UserAccess) {
	s := treeScope{ctx: ctx, user: core.UserAccess{IsAdmin: true}, view: view}
	if caller != nil {
		s.user = *caller
		s.preview = true
	}
	s.bind(state, siteID)
}

// BindSharedTrees is BindTrees for a time-limited link: the visitor sees
// published entries within the rights of the creator and the shared document.
func BindSharedTrees(ctx context.Context, state *AppState, view *render.DocumentView, siteID, documentID int64, creator core.UserAccess) {
	treeScope{ctx: ctx, user: creator, preview: true, published: true, self: documentID, view: view}.bind(state, siteID)
}

func (s treeScope) bind(state *AppState, siteID int64) {
	ctx, view := s.ctx, s.view
	if state.Documents != nil && siteID > 0 {
		// Pages of a nested website keep the stored site of their parent, so
		// the start page tells which stored site belongs to the tree.
		stored := siteID
		root := sync.OnceValues(func() (string, bool) {
			sites, err := state.Documents.ListSites(ctx)
			if err != nil {
				return "", false
			}
			for _, current := range sites {
				if current.ID != siteID {
					continue
				}
				if current.RootDocumentID == nil {
					return "", true
				}
				start, err := state.Documents.Get(ctx, core.UserAccess{IsAdmin: true}, *current.RootDocumentID)
				if err != nil || start == nil || start.Path == "" {
					return "", false
				}
				stored = start.SiteID
				return strings.TrimSuffix(start.Path, "/"), true
			}
			return "", false
		})
		view.Tree.Documents = bindTree(s, core.ElementDocument, state.Documents, func(d *core.Document) (site.TreeNode, int, bool) {
			prefix, ok := root()
			if !ok || d.SiteID != stored || (!d.Published && (!s.preview || s.published && d.ID != s.self)) || d.Path != prefix && !strings.HasPrefix(d.Path, prefix+"/") {
				return site.TreeNode{}, 0, false
			}
			n := site.TreeNode{ID: d.ID, Key: d.Key, Path: d.Path, Type: d.Type, Published: d.Published, NavHidden: d.NavHidden, Label: d.NavName}
			if d.Path != prefix {
				n.ParentID = treeParent(d.ParentID)
			}
			if n.Label == "" {
				n.Label = d.SeoTitle
			}
			if n.Label == "" {
				n.Label = d.Key
			}
			if d.Type == core.DocumentTypeDocument {
				n.URL = strings.TrimPrefix(d.Path, prefix)
				if n.URL == "" {
					n.URL = "/"
				}
			}
			if d.Type == core.DocumentTypeLink {
				n.URL = s.link(state, d, prefix, stored)
			}
			return n, d.ChildCount, true
		})
	}
	if state.Assets != nil {
		sign := AssetLinkSigner(ctx, state.Assets, state.Config.SessionSecret)
		view.Tree.Assets = bindTree(s, core.ElementAsset, state.Assets, func(a *core.Asset) (site.TreeNode, int, bool) {
			n := site.TreeNode{ID: a.ID, ParentID: treeParent(a.ParentID), Key: a.Filename, Label: a.Filename, Path: a.Path, Type: a.Type}
			if a.Type != core.AssetTypeFolder {
				if !s.preview || s.published {
					ok, err := state.Assets.HasPublicReference(ctx, a.ID)
					if err != nil || !ok {
						return n, 0, false
					}
				}
				n.URL = sign(fmt.Sprintf("/asset/%d", a.ID), AssetLinkContent, a.ID)
			}
			return n, a.ChildCount, true
		})
	}
	if state.Objects != nil {
		view.Tree.Objects = bindTree(s, core.ElementObject, state.Objects, func(o *core.Object) (site.TreeNode, int, bool) {
			return site.TreeNode{ID: o.ID, ParentID: treeParent(o.ParentID), Key: o.Key, Label: o.Key, Type: o.Type, Path: o.Path, Published: o.Published}, o.ChildCount, s.preview && !s.published || o.Published
		})
	}
}

func (s treeScope) link(state *AppState, d *core.Document, prefix string, siteID int64) string {
	for i := 0; i < 32; i++ {
		if d.LinkDocumentID == nil {
			if d.LinkAssetID != nil {
				if n := s.view.Tree.Assets.ByID(*d.LinkAssetID); n != nil {
					return n.URL
				}
				return ""
			}
			if site.ValidRedirect(d.LinkTarget) {
				return d.LinkTarget
			}
			return ""
		}
		target, err := state.Documents.Get(s.ctx, s.user, *d.LinkDocumentID)
		if err != nil || target == nil || target.SiteID != siteID || !target.Published {
			return ""
		}
		if target.Path != prefix && !strings.HasPrefix(target.Path, prefix+"/") {
			return ""
		}
		if target.Type == core.DocumentTypeDocument {
			if target.Path == prefix {
				return "/"
			}
			return strings.TrimPrefix(target.Path, prefix)
		}
		if target.Type != core.DocumentTypeLink {
			return ""
		}
		d = target
	}
	return ""
}
