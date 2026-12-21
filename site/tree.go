package site

import (
	"cmp"
	"slices"
	"strings"
)

// Trees provides request-scoped, read-only element lookups.
type Trees struct{ Documents, Assets, Objects Tree }

// TreeNode carries display metadata only. URL is empty for non-clickable nodes.
type TreeNode struct {
	ID, ParentID                int64
	Key, Path, Type, Label, URL string
	Published, NavHidden        bool
	leaf                        bool
}

func (n TreeNode) AsLeaf() TreeNode { n.leaf = true; return n }

// TreeOptions filters results before applying a limit. Descending reverses
// the selected ordering. The default preserves the CMS order.
type TreeOptions struct {
	Sort, Type             string
	Descending, Navigation bool
	Limit                  int
}

// Tree is bound to the caller and the current site by the host.
type Tree struct {
	lookup   func(int64, string) *TreeNode
	children func(int64) []TreeNode
	property func(string) int64
}

func NewTree(lookup func(int64, string) *TreeNode, children func(int64) []TreeNode, property func(string) int64) Tree {
	return Tree{lookup, children, property}
}
func (t Tree) ByID(id int64) *TreeNode {
	if id <= 0 || t.lookup == nil {
		return nil
	}
	return t.lookup(id, "")
}
func (t Tree) ByPath(path string) *TreeNode {
	if !strings.HasPrefix(path, "/") || t.lookup == nil {
		return nil
	}
	return t.lookup(0, path)
}
func (t Tree) Property(key string) *TreeNode {
	if t.property == nil {
		return nil
	}
	return t.ByID(t.property(key))
}
func (t Tree) Parent(id int64) *TreeNode {
	if n := t.ByID(id); n != nil {
		return t.ByID(n.ParentID)
	}
	return nil
}
func (t Tree) Children(id int64, options ...TreeOptions) []TreeNode {
	return t.list(id, 0, false, options)
}
func (t Tree) Descendants(id int64, options ...TreeOptions) []TreeNode {
	return t.list(id, 0, true, options)
}
func (t Tree) Siblings(id int64, options ...TreeOptions) []TreeNode {
	if n := t.ByID(id); n != nil {
		return t.list(n.ParentID, id, false, options)
	}
	return nil
}
func (t Tree) HasChildren(id int64, options ...TreeOptions) bool {
	return len(t.Children(id, options...)) > 0
}
func (t Tree) list(id, exclude int64, deep bool, opts []TreeOptions) []TreeNode {
	if t.children == nil || t.ByID(id) == nil {
		return nil
	}
	var o TreeOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	if o.Limit <= 0 || o.Limit > 1000 {
		o.Limit = 1000
	}
	seen := map[int64]bool{id: true}
	queue := []int64{id}
	var out []TreeNode
	for len(queue) > 0 {
		rows := slices.Clone(t.children(queue[0]))
		queue = queue[1:]
		slices.SortStableFunc(rows, func(a, b TreeNode) int {
			if o.Descending {
				a, b = b, a
			}
			switch o.Sort {
			case "id":
				return cmp.Compare(a.ID, b.ID)
			case "key":
				return strings.Compare(strings.ToLower(a.Key), strings.ToLower(b.Key))
			case "label":
				return strings.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label))
			case "path":
				return strings.Compare(a.Path, b.Path)
			}
			return 0
		})
		if o.Descending && o.Sort == "" {
			slices.Reverse(rows)
		}
		for _, n := range rows {
			if n.ID <= 0 || seen[n.ID] || n.ID == exclude || o.Navigation && (!n.Published || n.NavHidden) {
				continue
			}
			if len(seen) > 1000 {
				return out
			}
			seen[n.ID] = true
			if deep && !n.leaf {
				queue = append(queue, n.ID)
			}
			if o.Type != "" && o.Type != n.Type || o.Navigation && n.URL == "" {
				continue
			}
			out = append(out, n)
			if len(out) == o.Limit {
				return out
			}
		}
	}
	return out
}
