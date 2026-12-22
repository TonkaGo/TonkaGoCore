package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func (s *DocumentService) counterpart(ctx context.Context, a core.UserAccess, d core.Document, lang string) (*core.Document, error) {
	if d.TranslationGroupID == nil {
		return nil, nil
	}
	store.PageDependsOn(ctx, "documents")
	rows, err := s.documents.ListByTranslationGroup(ctx, *d.TranslationGroupID)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if !strings.EqualFold(row.Language, lang) {
			continue
		}
		if row.SiteID != d.SiteID || !a.Allows(core.ElementDocument, row.Path, core.RightView) {
			return nil, core.ErrForbidden
		}
		return &row, nil
	}
	return nil, nil
}

func baseLocale(language string) string {
	code, _, _ := strings.Cut(strings.ReplaceAll(language, "-", "_"), "_")
	return code
}

// Prefer the closest linked ancestor, even when the locale and URL differ.
func (s *DocumentService) translationParent(ctx context.Context, a core.UserAccess, uid int64, src core.Document, lang string) (string, *int64, error) {
	var missing []core.Document
	for id := src.ParentID; id != nil; {
		parent, err := s.Get(ctx, a, *id)
		if err != nil {
			return "", nil, err
		}
		if parent == nil || parent.SiteID != src.SiteID {
			return "", nil, core.ErrNotFound
		}
		dst, err := s.counterpart(ctx, a, *parent, lang)
		if err != nil {
			return "", nil, err
		}
		if dst == nil && strings.EqualFold(parent.Key, baseLocale(parent.Language)) && parent.ParentID != nil {
			sibling, err := s.GetByPath(ctx, a, joinDocumentPath(strings.TrimSuffix(parent.Path, "/"+parent.Key), strings.ToUpper(baseLocale(lang))))
			if err != nil {
				return "", nil, err
			}
			if sibling != nil && sibling.SiteID == src.SiteID && sibling.Language == lang && sibling.Type == parent.Type && sibling.TranslationGroupID == nil {
				if err = s.LinkTranslation(ctx, a, parent.ID, sibling.ID); err != nil {
					return "", nil, err
				}
				dst = sibling
			}
		}
		if dst != nil {
			for i := len(missing) - 1; i >= 0; i-- {
				d := missing[i]
				path := joinDocumentPath(dst.Path, d.Key)
				next, err := s.GetByPath(ctx, a, path)
				if err != nil {
					return "", nil, err
				}
				if next == nil {
					created, err := s.Create(ctx, a, uid, core.NewDocument{SiteID: src.SiteID, ParentID: &dst.ID, Key: d.Key, Type: core.DocumentTypeFolder, Language: lang})
					if err != nil {
						return "", nil, err
					}
					next = &created
				}
				if next.SiteID != src.SiteID || next.Language != lang || next.Type == core.DocumentTypeLink {
					return "", nil, core.ErrConflict
				}
				if d.Type == core.DocumentTypeFolder && next.Type == d.Type {
					if err := s.LinkTranslation(ctx, a, d.ID, next.ID); err != nil {
						return "", nil, err
					}
				}
				dst = next
			}
			return dst.Path, &dst.ID, nil
		}
		missing = append(missing, *parent)
		id = parent.ParentID
	}
	path := translationTargetParentPath(src.Path, src.Language, lang)
	id, err := s.ensureDocumentPath(ctx, a, uid, src.SiteID, path)
	return path, id, err
}

// TranslateBranch uses a bundle-supplied text transform. Existing targets
// are traversal anchors, never replacements for editorial changes.
func (s *DocumentService) TranslateBranch(ctx context.Context, a core.UserAccess, uid, id int64, lang string, tree bool, targetID int64, progress func(int, int, string), transform func(core.Document, []core.DocumentEditable) ([]core.DocumentEditable, error)) (int, int, error) {
	root, err := s.Get(ctx, a, id)
	if err != nil {
		return 0, 0, err
	}
	if root == nil {
		return 0, 0, core.ErrNotFound
	}
	if lang == "" || strings.EqualFold(root.Language, lang) || root.Path == "/" {
		return 0, 0, core.ErrInvalid
	}
	if targetID != 0 {
		if !tree || targetID < 1 {
			return 0, 0, core.ErrInvalid
		}
		target, err := s.Get(ctx, a, targetID)
		if err != nil {
			return 0, 0, err
		}
		if target == nil {
			return 0, 0, core.ErrNotFound
		}
		if target.SiteID != root.SiteID || target.Language != lang || target.Type != root.Type ||
			target.Path == "/" || strings.HasPrefix(target.Path, root.Path+"/") || strings.HasPrefix(root.Path, target.Path+"/") {
			return 0, 0, core.ErrInvalid
		}
		if err = s.LinkTranslation(ctx, a, root.ID, target.ID); err != nil {
			return 0, 0, err
		}
	}
	// Snapshot only the visible source branch before creating any targets.
	childrenByID := map[int64][]core.Document{}
	queue := []core.Document{*root}
	for i := 0; tree && i < len(queue); i++ {
		d := queue[i]
		rows, err := s.ListChildren(ctx, a, d.ID)
		if err != nil {
			return 0, 0, err
		}
		for _, c := range rows {
			if c.SiteID != root.SiteID || c.Language != root.Language {
				continue
			}
			childrenByID[d.ID] = append(childrenByID[d.ID], c)
			queue = append(queue, c)
		}
	}
	made, kept := 0, 0
	var visit func(core.Document, *core.Document) error
	visit = func(src core.Document, parent *core.Document) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if src.SiteID != root.SiteID || src.Language != root.Language {
			return nil
		}
		if progress != nil {
			progress(made+kept, len(queue), src.Path)
		}
		if err := requireRight(a, core.ElementDocument, src.Path, core.RightSave); err != nil {
			return err
		}
		dst, err := s.counterpart(ctx, a, src, lang)
		if err != nil {
			return err
		}
		if src.ID == root.ID && targetID != 0 && (dst == nil || dst.ID != targetID) {
			return core.ErrConflict
		}
		if parent != nil && dst != nil && (dst.ParentID == nil || *dst.ParentID != parent.ID) {
			return core.ErrConflict
		}
		children := childrenByID[src.ID]
		key := src.Key
		var pid *int64
		if parent != nil {
			pid = &parent.ID
		} else if dst == nil {
			if tree || strings.EqualFold(src.Key, baseLocale(src.Language)) {
				pid = src.ParentID
				code := baseLocale(lang)
				if code == "" {
					return core.ErrInvalid
				}
				key = strings.ToUpper(code)
				if strings.EqualFold(key, src.Key) {
					key = lang
				}
			} else {
				_, pid, err = s.translationParent(ctx, a, uid, src, lang)
				if err != nil {
					return err
				}
			}
		}
		if dst == nil && pid != nil {
			p, err := s.Get(ctx, a, *pid)
			if err != nil {
				return err
			}
			if p == nil || p.SiteID != root.SiteID {
				return core.ErrNotFound
			}
			path := joinDocumentPath(p.Path, key)
			dst, err = s.GetByPath(ctx, a, path)
			if err != nil {
				return err
			}
			if dst != nil {
				if dst.Language != lang || dst.SiteID != root.SiteID || dst.Type != src.Type || dst.TranslationGroupID != nil {
					return core.ErrConflict
				}
				if err = s.LinkTranslation(ctx, a, src.ID, dst.ID); err != nil {
					return err
				}
			}
		}
		if dst != nil && (dst.ID == root.ID || strings.HasPrefix(dst.Path, root.Path+"/")) {
			return core.ErrConflict
		}
		if dst != nil && !a.Allows(core.ElementDocument, dst.Path, core.RightSave) {
			return core.ErrForbidden
		}
		content := src.Type == core.DocumentTypeDocument || src.Type == core.DocumentTypeSnippet || src.Type == core.DocumentTypeEmail
		fill := dst == nil
		if dst != nil && content && !dst.Published {
			fill, err = s.documents.EmptyTranslation(ctx, dst.ID)
			if err != nil {
				return err
			}
		}
		if fill {
			if dst == nil {
				path := "/"
				if pid != nil {
					p, err := s.Get(ctx, a, *pid)
					if err != nil {
						return err
					}
					if p == nil {
						return core.ErrNotFound
					}
					path = p.Path
				}
				if err := requireRight(a, core.ElementDocument, path, core.RightCreate); err != nil {
					return err
				}
			}
			var rows []core.DocumentEditable
			if content {
				rows, err = s.WorkingEditables(ctx, a, src.ID)
				if err != nil {
					return err
				}
				rows, err = transform(src, rows)
				if err != nil {
					return err
				}
			}
			if dst == nil {
				created, err := s.Create(ctx, a, uid, core.NewDocument{SiteID: src.SiteID, ParentID: pid, Key: key, Type: src.Type, Template: src.Template, Controller: src.Controller, Language: lang, SortIndex: src.SortIndex})
				if err != nil {
					return err
				}
				dst = &created
				if err = s.LinkTranslation(ctx, a, src.ID, dst.ID); err != nil {
					return err
				}
				if src.Type == core.DocumentTypeLink {
					_, err = s.UpdateSettings(ctx, a, dst.ID, core.Document{Language: lang, LinkTarget: src.LinkTarget, LinkDocumentID: src.LinkDocumentID, LinkAssetID: src.LinkAssetID})
					if err != nil {
						return err
					}
				}
			}
			if len(rows) > 0 {
				if _, err = s.SaveEditables(store.RequireEmptyTranslation(ctx), a, uid, dst.ID, rows); err != nil {
					return err
				}
			}
			made++
		} else {
			kept++
		}
		for _, c := range children {
			if err := visit(c, dst); err != nil {
				return fmt.Errorf("%s: %w", c.Path, err)
			}
		}
		return nil
	}
	err = visit(*root, nil)
	return made, kept, err
}
